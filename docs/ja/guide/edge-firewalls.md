# エッジファイアウォール {#edge-firewalls}

[すべてのドキュメント](README.md)

Shieldon は誰を BAN するかを決定します。エッジファイアウォール（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF）を使うと、これらのクライアントをサーバーに到達する前に遮断できます。永久 BAN をエッジへプッシュするのはパッケージ `edge` です。クラウド SDK は必要ありません。ドライバーは任意の `*http.Client` を介して各プロバイダーの REST API と通信し、リクエストへの署名も自ら行います（AWS SigV4、Google のサービスアカウント JWT、Azure のクライアント資格情報）。

- [プッシュされるもの](#what-is-pushed)
- [同期の実行](#running-the-sync)
- [プロバイダー](#providers)
- [エッジの背後でのクライアントの実際の IP アドレス](#the-real-client-ip-behind-an-edge)

## プッシュされるもの {#what-is-pushed}

- **永久 BAN と手動 BAN**：すべての手動 BAN（有効期限の有無を問わない）、永久 BAN にエスカレーションされた一時的な BAN、そしてステージが要求した無期限の BAN がプッシュされます。ステージが要求した有効期限付きの BAN はプッシュされません。
- **一時的な BAN はアプリケーション内に留まります**。ファイアウォールはこれらの訪問者にチャレンジを出し、訪問者は CAPTCHA を解くと BAN を解除できます。エッジで遮断されたクライアントには、それができません。
- **手動 BAN を優先し、続いて新しいものから順に、上限まで**プッシュします（上限は `NewDesiredBlocklist` の `maxEntries`）。そのため、自動の BAN が手動 BAN の枠を奪うことはありません。上限はプロバイダーの制限内に収めてください。

特殊用途の範囲（プライベート、ループバック、リンクローカル、CGNAT、ドキュメント用、マルチキャスト、予約済み）、`edge.NewSafety` に渡す `neverBlock` リスト（自社のサーバー、ロードバランサー、オフィスなど）、IP 許可リスト（`allowed`）、または信頼されたクローラーのステージが検証したクローラー（`trustedBotRule.IsVerified` を `NewSafety` の第 3 引数として渡します）のいずれかとアドレスが 1 つでも重なるエントリは、決してプッシュされません。

## 同期の実行 {#running-the-sync}

同期は実行のたびにプロバイダーのリストを読み取り、本来そこにあるべき BAN と比較して差分を適用します。そのため、解除された BAN や期限切れの BAN はリストから取り除かれ、実行の失敗や障害、手作業による編集があっても次回の実行で正しい状態に戻ります。Shieldon は自分が追加していないものをすべて削除するため、1 つの WAF ルールでブロックする **Shieldon 専用のリストを用意してください**。同期は cron などから、たとえば 5 分ごとに実行し、リクエストの処理経路上では決して実行しないでください：

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` が全体として失敗することはありません。各プロバイダーの `edge.SyncResult` に、何が変更されたか、失敗した場合はその理由が記録されます（認証情報は伏せられます）。`dryRun` は差分を計算するだけで、何も変更しません。
- 同じリストに対する同期は、一度に 1 つだけ実行してください。
- `actions.SyncEdge` は同じ同期を実行し、各結果をエッジ状態ストア（`sqlstore.NewEdgeStateRepository`）に記録して、`events.EdgeSynced` を発行します。`actions.KeepOffEdge` は、保存済みの `edge.never_block` 設定に範囲を追加します。

## プロバイダー {#providers}

`edge.FromSettings` は、環境変数から読み込んだようなフラットな設定からドライバーを構築します。設定がすべて空のプロバイダーは除外され、設定されているものの形式が不正なプロバイダーは除外されたうえで報告されます。以下のセットアップ手順と制限は、各プロバイダーのものです。それぞれのリンクは PHP 版プロジェクトの[エッジファイアウォールガイド](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers)に掲載されています。

### Cloudflare {#cloudflare}

アカウントレベルの **IP リスト** を 1 つ用意し、各ゾーンの 1 つの **WAF カスタムルール** から使用します。

1. アカウントに IP タイプのカスタムリスト（例：`shieldon_bans`）を作成します。このリストは他の用途に使用しないでください。
2. ゾーンに WAF カスタムルールを追加し、式を `ip.src in $shieldon_bans`、アクションを Block にします。
3. そのアカウントに対して **Account Filter Lists Edit** の権限のみを持つ API トークンを作成します。
4. `cloudflare_api_token`、`cloudflare_account_id`、`cloudflare_list_id` を設定します。

IP リストは、IPv4 では /8 から /32、IPv6 では /12 から /128 の範囲を受け付けます。すべてのカスタムリストを合計したリスト項目数の上限は、Free、Pro、Business で 10,000、Enterprise で 500,000 です。

### AWS WAF {#aws-waf}

2 つの **IP セット**（`IPV4` 用と `IPV6` 用）を用意し、それぞれを Web ACL の Block ルールから参照します。

1. Web ACL と同じリージョンに IP セットを作成します（CloudFront の場合は、`us-east-1` でスコープを `CLOUDFRONT` にします）。これらのセットは他の用途に使用しないでください。
2. Web ACL にルールを追加し、各セットに対して「IP set」の一致条件を設定して、アクションを Block にします。
3. 2 つのセットの ARN に対する `wafv2:GetIPSet` と `wafv2:UpdateIPSet` のみを許可した、同期用の IAM ID を作成します。
4. `aws_access_key_id`、`aws_secret_access_key`、`aws_region`、`aws_ipv4_set_name` と `aws_ipv4_set_id`、`aws_ipv6_set_name` と `aws_ipv6_set_id`、および `aws_scope`（デフォルトの `REGIONAL`、または `CLOUDFRONT`）を設定します。一時的な認証情報を使う場合は、`aws_session_token` も設定します。

IP セットあたりの上限は 10,000 アドレスです。上限は IP バージョンごとに 10,000 以内に収めてください。中国リージョンと分離リージョンは拒否されます。

### Google Cloud Armor {#google-cloud-armor}

Network Security の **アドレスグループ**（IPv4 用と IPv6 用に 1 つずつ）を、グローバルなバックエンドセキュリティポリシーの 1 つの拒否ルールから参照します。Cloud Armor Enterprise が必要です。

1. Network Security API を有効にします。
2. `gcloud network-security address-groups create` でグループを作成します（`--type IPv4` または `IPv6`、`--purpose CLOUD_ARMOR`、および `--capacity` を指定）。
3. 拒否ルールを追加します：`evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`。
4. `networksecurity.addressGroups.get`、`networksecurity.addressGroups.update`、`networksecurity.operations.get` のみを持つカスタムロールを付与したサービスアカウントを作成し、その JSON キーを作成します。
5. `google_credentials`（JSON キー、またはそれを格納したファイルのパス）、`google_ipv4_group` と `google_ipv6_group` のいずれかまたは両方、さらに必要に応じて `google_project_id` と `google_location`（`global`）を設定します。

### Azure WAF {#azure-waf}

**Front Door** または **Application Gateway** の WAF ポリシーで、`IPMatch` 条件を持つカスタムルールを使用します。ドライバーは `ShieldonBans1`、`ShieldonBans2`、... という名前で優先度 90 以上のルールを管理し、ポリシー内のその他のルールは読み取ったままの状態で残します。

1. ポリシー内の優先度 `azure_first_priority` から `azure_first_priority + azure_max_rules - 1` までを空けておいてください。
2. Entra ID にクライアントシークレット付きのアプリを登録し、そのサービスプリンシパルに、対象のポリシーに限定して、ポリシーの種類に応じた `read` と `write` の権限を付与します。
3. `azure_tenant_id`、`azure_client_id`、`azure_client_secret`、`azure_subscription_id`、`azure_resource_group`、`azure_policy_name`、および `azure_policy_type`（デフォルトの `front_door`、または `application_gateway`）を設定します。

Front Door では、ドライバーはクライアントが偽装できないアドレスである `SocketAddr` を照合します。クライアントは `X-Azure-SocketIP` を読み取る `httpx.ForEdge(enums.TrustedEdgeAzure, ...)` で取得してください。そうすることで、ルールとファイアウォールが同じアドレスを対象にします。Application Gateway の `IPMatch` は IPv4 のみに対応しています。

## エッジの背後でのクライアントの実際の IP アドレス {#the-real-client-ip-behind-an-edge}

エッジの背後では、接続はエッジから届くため、そのままではすべての BAN がエッジのアドレスに対して行われてしまいます。訪問者は `httpx.ForEdge` で構築してください（[ミドルウェア](middleware.md#behind-a-cdn-or-a-load-balancer)を参照）。エッジのヘッダーは、接続がエッジの公開している範囲、またはあなたが指定したプロキシから来た場合にのみ読み取られ、`X-Forwarded-For` は右から順にたどられます。

これらの範囲は公開日とともにモジュールに同梱されています。より新しい範囲を使うには、定期ジョブで取得し（Cloudflare と AWS の範囲は公開されています。`httpx.EdgeSource` が URL を返し、`httpx.ParseEdgeRanges` がレスポンスを解析します）、`httpx.WriteEdgeRanges` ですべてのサーバーが読み取るディレクトリに書き込んで、`httpx.LoadEdgeRanges` で読み込みます。AWS Application Load Balancer には公開された範囲がないため、そのサブネットをプロキシに追加してください。
