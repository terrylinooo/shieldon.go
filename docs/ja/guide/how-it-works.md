# 仕組み {#how-it-works}

[すべてのドキュメント](README.md)

このページでは、Shieldon がリクエストに対して何を行うかを説明します。使用する用語、防御レイヤー、すべてのリクエストが通過する検査パイプライン、パイプラインが下す判定、判定を行うルールとフィルター、そしてその後に続く BAN について解説します。

## 用語 {#terms}

| 用語 | 意味 |
|---|---|
| ステージ（Stage） | 検査パイプラインの 1 ステップ。ルールまたはフィルターを指します（`inspection.Stage`）。 |
| ルール（Rule） | リクエストの見た目（アドレス、ユーザーエージェント、ヘッダー、パス）から判定するステージ。パッケージは `inspection/checks` です。 |
| フィルター（Filter） | クライアントの経時的な振る舞い（カウント）から判定するステージ。パッケージは `inspection/filters` です。 |
| 判定（Verdict） | ステージが下す決定：許可（allow）、拒否（deny）、チャレンジ（challenge）、キュー（queue）のいずれか（`inspection.Verdict`）。 |
| ブロック（Blocked） | 許可（allow）以外の判定を受けたリクエスト。 |
| 信頼されたクローラー（Trusted crawler） | DNS によって検証された検索エンジンのクローラー（Google、Bing など）。 |
| 一時的な BAN（Temporary ban） | ステージ（通常はフィルター）が訪問者にチャレンジを出したときに開始される BAN。一定時間が経過するか、訪問者が CAPTCHA を解くと解除されます。 |
| 永久 BAN（Permanent ban） | 自然に解除されることがなく、CAPTCHA でも解除できない BAN。エスカレーションによる BAN、有効期限なしの手動 BAN、または有効期限なしのステージ要求 BAN が該当します。これらと有効期限付きの手動 BAN は、[エッジファイアウォール](edge-firewalls.md)へプッシュされます。 |
| 手動 BAN（Manual ban） | `actions.BanIP` で作成された BAN（有効期限の有無を問いません）。CAPTCHA では解除できません。 |
| ステージ要求 BAN（Stage-requested ban） | ハニーポットのように、拒否時にステージ自身が要求する BAN。デフォルトでは 1 日間、または無期限です。 |

## レイヤー {#the-layers}

![Shieldon のレイヤー：リクエストは最初にエッジのブロックリスト（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF）を通過して BAN 済みクライアントが落とされ、次に Go アプリのファイアウォールミドルウェアと検査パイプラインに到達して allow、deny 403、challenge CAPTCHA、または queue 503 を返します。期限付きの BAN はアプリ内に留まり、永久 BAN（エスカレーションによるもの、デフォルトでは無効）と手動 BAN はエッジへプッシュされます。](../../images/layers.svg)

Shieldon はアプリの内部、ハンドラーの前段で動作します。不審なクライアントには CAPTCHA と一時的な BAN が科され、そのままアクセスを続けるクライアントは永久 BAN にすることができます。永久 BAN は[エッジファイアウォール](edge-firewalls.md)へプッシュできるため、クライアントはサーバーに到達する前に遮断されます。

## 検査パイプライン {#the-inspection-pipeline}

![リクエストが検査パイプラインを通過する流れ：ステージは順番に実行され、最初に IP ルールと保存済みルール、次に信頼されたクローラー、ハニーポット、スキャナープローブ、その他のルール、最後にフィルターが実行されます。最初に判定を返したステージが決定を下します。allow はリクエストをアプリへ通し、deny は 403 を返し、challenge は CAPTCHA を表示して一時的な BAN を開始し、queue は 503 を返します。どのステージも判定を下さなかったリクエストは許可されます。](../../images/pipeline.svg)

各リクエストは `httpx.VisitorFactory` によって `inspection.Visitor`（アドレス、ユーザーエージェント、ヘッダー、セッション、メソッド、パス）に変換されます。`shieldon.Firewall` はそれを `inspection.InspectionPipeline` に通し、あなたが構築したステージを指定した順番に実行します。最初に判定を返したステージが決定を下し、すべてのステージを通過した訪問者は許可されます（このケースは `Verdict.Undecided()` で表されます）。

PHP 版プロジェクトが採用している順序は、出発点として適しています：

| ステージ | コンストラクター | 判定基準 |
|---|---|---|
| IP ルール | `checks.NewIPRule` | IP の許可リストと拒否リスト（アドレスと CIDR 範囲）。 |
| ルールリスト | `checks.NewRuleListRule` | ルールストアに保存された許可と BAN。 |
| 信頼されたクローラー | `checks.NewTrustedBotRule` | 逆引き DNS と正引き DNS で検証された検索エンジン。 |
| ハニーポット | `checks.NewHoneypotRule` | [おとり URL](honeypot.md) へのリクエスト。 |
| スキャナープローブ | `checks.NewProbeRule` | [脆弱性スキャナー](scanner-probes.md)が試行するパス。 |
| ユーザーエージェント | `checks.NewUserAgentRule` | 拒否するユーザーエージェントの文字列断片。 |
| ヘッダー | `checks.NewHeaderRule` | 拒否するヘッダー値、およびリクエストに必須のヘッダー。 |
| 逆引き DNS | `checks.NewRDNSRule` | クライアントの逆引き DNS 名。PHP のデフォルトでは無効です。 |
| 頻度 | `filters.NewFrequencyFilter` | 秒、分、時間、日ごとのリクエスト数。 |
| Cookie | `filters.NewCookieFilter` | Cookie を設定するスクリプトをクライアントが実行したかどうか。 |
| Referer | `filters.NewRefererFilter` | `Referer` のないリクエスト。 |
| クライアントあたりのセッション数 | `filters.NewMultiSessionFilter` | クライアントあたりの異なるセッション数。 |
| オンライン訪問者数 | `filters.NewSessionLimitFilter` | 同時にオンラインの訪問者数。 |

ルールはフィルターより前に配置してください。許可された IP や信頼されたクローラーは、自身のルールより後のすべてのステージをスキップします。構築しなかったステージにはコストが一切かかりません。`pipeline.Judge` はステージ構成をチェックし、PHP 版のパネルが警告するのと同じ誤り（たとえば BAN を行うステージが許可を行うステージより上に配置されている場合など）を警告します。[ルールコンポーネント](rule-components.md)を参照してください。

## 判定 {#verdicts}

| 判定 | コンストラクター | [ミドルウェア](middleware.md)から訪問者に返される結果 |
|---|---|---|
| allow | `inspection.Allow` | あなたのハンドラー。 |
| deny | `inspection.Deny` | 403 ページ。 |
| challenge | `inspection.Challenge` | [CAPTCHA](captcha.md) を含む 403 ページ。解くと訪問者の一時的な BAN が解除され、カウントがリセットされて、元々リクエストしたページへ戻されます。 |
| queue | `inspection.Queue` | サイトが混雑していることを伝える 503 ページ（オンライン数の上限）。 |

`Verdict.VisibleContext()` は訪問者に見せてもよい情報（`retry_after`、キューの `position`）です。`Context()` と `Detail()` はルールの内容を含む可能性があるため、ログ専用として扱ってください。判定のテストには `IsAllowed()` を使い、独自の値との比較は行わないでください。どのステージも判定を下さなかったリクエストは、理由が空の許可（allow）になるためです。

## ルール {#rules}

- **IP ルール**：IPv4・IPv6 アドレスおよび CIDR 範囲。許可リストが優先され、`denyAll` は許可されていない全員を拒否します。
- **ルールリスト**：ルールストアに保存された許可と BAN（手動の許可と BAN、一時的な BAN、ステージが要求した BAN）。
- **信頼されたクローラー**：Google、Bing、Yahoo、Yandex、Facebook、Twitter（`checks.DefaultTrustedBots()`）、および独自に追加したクローラーを、逆引き DNS と正引き DNS で検証します。信頼されたクローラーは許可され、そのユーザーエージェントを騙るなりすましは拒否されます。結果はアドレスごとに記憶され、新しいアドレスの検証はクライアント単位および全体のルックアップ予算内で行われるため、偽クローラーが大量に押し寄せても全リクエストが DNS ルックアップで足止めされることはありません。`dns.SystemResolver` をラップした `dns.CachedResolver` を渡してください。
- **ハニーポット**：おとり URL をリクエストしたクライアントを BAN します。[ハニーポット](honeypot.md)を参照してください。
- **スキャナープローブ**：`/.env` や `/wp-login.php` など、スキャナーが試行するパスを拒否し、試行を続けるクライアントを BAN します。[スキャナープローブ](scanner-probes.md)を参照してください。
- **ユーザーエージェント**：拒否するユーザーエージェントの文字列断片（SEO クローラーやアーカイバーなど）、および任意で空のユーザーエージェントを拒否します。
- **ヘッダー**：拒否するヘッダー値、およびすべてのブラウザーが送信するためリクエストに必須とするヘッダーを指定します。
- **逆引き DNS**：指定したドメイン配下のホスト名を拒否し、任意でホスト名を持たないクライアントや、ホスト名が元のアドレスに正引きで戻らないクライアントも拒否します。新しいアドレスごとにルックアップ予算なしで DNS を照会するため、CDN やプロキシのレート制限など、件数を抑えられる仕組みの背後でのみ使用してください。

## フィルター {#filters}

フィルターは各クライアントの行動をカウントし、上限を超えたクライアントにチャレンジを出します：

- **頻度**：秒、分、時間、日ごとのリクエスト数。各上限は `filters.FrequencyConfig` 内の `*int` で、nil にするとその上限はオフになります。`DefaultFrequencyConfig()` は何も設定しないため、必要な上限を自分で設定してください。PHP 版プロジェクトのデフォルトは 5、60、1,000、5,000 です。
- **Cookie**：JavaScript によって設定される Cookie。ページの `<head>` に `CookieFilter.Script(nonce)` を出力してください。これを一度も実行しないクライアントにはチャレンジが出されます。[JavaScript Cookie](javascript-cookie.md) を参照してください。
- **Referer**：`Referer` のないリクエスト。
- **クライアントあたりのセッション数**：クライアントあたりの異なるセッション数（ミドルウェアの `SessionID` オプション）。
- **オンライン訪問者数**：同時にオンラインの訪問者数。チャレンジではなく、上限を超えた訪問者はキューに入れられます（503）。訪問者はセッション単位でカウントされるため、セッション Cookie を破棄するボットはリクエストごとに新しい枠を取ってしまいます。頻度フィルターを前段に配置したままにしてください。

クライアントは IPv4 アドレスまたは IPv6 ネットワーク（デフォルトは `/64`、各フィルターの設定の `IPv6Prefix`）で識別されます。カウントはカウンターストアに保持され、すべてのサーバーで共有する必要があります（[ストレージ](storage.md)）。

## BAN {#bans}

- **一時的な BAN**（`rules.NewTemporaryBans` で作成し、`shieldon.WithTemporaryBans` で渡します）。ステージからチャレンジを受けた訪問者は指定した秒数（PHP のデフォルトでは 1 時間）BAN され、CAPTCHA を解くか BAN が終了するまで、すべてのリクエストで CAPTCHA が表示されます。これを使わない場合、チャレンジは上限に達したウィンドウの期間中のみ続きます。
- **エスカレーション**（PHP 版と同様にデフォルトではオフ）。`rules.DefaultEscalation()`（または `rules.NewEscalation`）を `checks.NewRuleListRule` に渡します。BAN された訪問者が短時間に連続してリクエストを送り続けると（10 回のリクエストが、それぞれ前回から最大 5 秒以内に行われた場合。1,800 秒の間隔が空くとカウントはリセットされます）、永久 BAN になります。BAN 中の訪問者からのリクエストごとに書き込みが 1 回発生します。有効にする際は注意してください。通常の利用者でも引っかかることがあります（チャレンジページをリロードする人、1 画面で複数のリクエストを発行する SPA、1 つのアドレスの背後にいる多数のユーザーなど）。
- **手動 BAN** は `actions.BanIP` で作成します。CAPTCHA では解除できません。`actions.UnbanIP` で BAN を解除し、`actions.AllowIP` でアドレスを許可します。
- **ステージが要求する BAN**。[ハニーポット](honeypot.md)と[スキャナープローブ](scanner-probes.md)は自らクライアントを BAN します。独自のステージからも、`inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))`（または `inspection.BanForGood()`）を返すことで同様に BAN できます。これらの BAN は、`shieldon.WithRequestedBans` で渡した `rules.RequestedBans` によって保存されます。

BAN はルールリストのステージによって読み取られます。このステージがない場合、一時的な BAN は保存はされても、何にも作用しません。永久 BAN は[エッジファイアウォール](edge-firewalls.md)へプッシュできます。

## イベント {#events}

ファイアウォールとアクションはイベントを発行します（パッケージ `events`）：`VisitorBlocked`、`IPBanned`、`BanEscalated`、`CaptchaPassed`、`IPUnbanned`、`IPAllowed`、`AllowRevoked`、`CountersReset`、`ExpiredPruned`、`SettingsUpdated`、`EdgeSynced` です。`shieldon.WithEvents` で `dispatch.EventDispatcher` を渡し、`dispatch.On` でリッスンします：

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

PHP 版のパネルのようにブロックしたリクエストのログを残すには、このようなリスナーから `logs.Repository`（SQL 版は `sqlstore.NewLogRepository`）を使って書き込んでください。

## 関連項目 {#see-also}

- [ミドルウェア](middleware.md)と[フレームワーク](frameworks.md)。
- [設定](configuration.md)：実行時設定とアクション。
