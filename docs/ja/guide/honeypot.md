# ハニーポット {#honeypot}

[すべてのドキュメント](README.md)

スキャナーはサイトのスクリプトから API エンドポイントを抜き出し、それらを試行します。ハニーポットは、そうしたスキャナーにわざと見つけさせるエンドポイントを用意します。決済・注文・アカウント用のエンドポイントに見えるおとり URL をビルド済みの JavaScript に埋め込んでおきます。人間がこれらをリクエストすることはありません。

![ハニーポットの仕組み：TrapGenerator がおとりパスを shieldon-honeypot.json に書き出し、ビルド時にそれらのパスを参照するおとりコードがビルド済みの JavaScript に埋め込まれます。おとりをリクエストしたスキャナーは拒否されて BAN されます。一方、クロスサイトのブラウザーリクエストは拒否されてログに記録されますが、デフォルトでは BAN されません。](../../images/honeypot.svg)

## 設定方法 {#setting-it-up}

`honeypot.TrapGenerator` でトラップファイルを一度だけ作成し、`honeypot.TrapFile` で保存します。`checks.HoneypotRule` は、パイプライン内で IP ルール、保存済みルール、信頼されたクローラーより後に配置してください。さらに、ステージが要求する BAN を保存できるよう、ファイアウォールに `rules.RequestedBans` を渡します：

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

ビルド時に、これらのパスをスクリプトへ埋め込む必要があります。パスの一覧は `traps.Load().Traps()` で取得できます。ファイルが存在しないか使用できない場合、`Load` は nil を返し、その理由は `Problem()` で確認できます。ジェネレーターの第 3 引数を使うと、アプリが実際に提供しているパスを除外できます。ルーティングされているかどうかにかかわらず、すべてのリクエストがファイアウォールに届く必要があります。そのため、[ミドルウェア](middleware.md)でルーター全体をラップしてください。

## トラップの動作 {#what-a-trap-does}

トラップへのリクエストは、メソッドを問わず拒否されます。そのアドレスは `BanSeconds` の間 BAN されます（デフォルトは 1 日）。nil を指定すると永久 BAN となり、[エッジファイアウォール](edge-firewalls.md)にもプッシュされます。このリクエストは理由 `honeypot` としてログに記録され、`honeypot_ban` として[アラート](alerts.md)が送信されます。

## BAN されないヒット {#hits-that-do-not-ban}

一部のヒットは、BAN せずに拒否だけを行います。これは、第三者がハニーポットを悪用してあなたのサイトの訪問者を BAN させるのを防ぐためです：

- サイト自身のスクリプトによる fetch ではない、ブラウザーからのリクエスト。BAN の対象になるのは、`Sec-Fetch-Site` が `same-origin`（または `none`）、`Sec-Fetch-Dest` が `empty`、`Sec-Fetch-Mode` が `cors`（または `same-origin`）で、かつ `Sec-Purpose` を含まないリクエストだけです。したがって、他サイト上でトラップを指す `<img>`、トラップへのリンク、ユーザーが投稿した HTML 内の `<a ping>` や `<link rel=prefetch>` によって誰かが BAN されることはありません。これらのヘッダーを一切含まないリクエスト（スキャナー、スクリプト、コマンドラインクライアント）は、`Sec-Purpose` を送信していない限り BAN されます。

  ただし、これらのヘッダーはクライアントの自己申告にすぎません。すべてのリクエストで `Sec-Fetch-Site: cross-site` を送信するスキャナーは BAN を免れます（トラップへのリクエストは、いずれも引き続き拒否されます）。`BanCrossSite: true` を指定すると、こうしたリクエストも BAN されます。その代わり、デフォルト設定が防いでいる攻撃を許すことになります。つまり、訪問者が開いた任意のページが `<img>` にトラップを仕込み、その訪問者を BAN させることができてしまいます。詳しくは[他サイト向けに行われたリクエストの BAN](cross-site-bans.md) を参照してください。
- 内部アドレス（ループバック、プライベート、CGNAT）からのリクエスト。ミドルウェアに設定していないプロキシの背後では、すべてのクライアントがそのプロキシとして見えます。そのアドレスを BAN すると、全員が BAN されてしまいます。まず信頼済みプロキシを設定してください。
- クローラーのユーザーエージェントを名乗っているものの、信頼されたクローラーのステージで検証できなかったクライアント。この場合の BAN は最大 10 分間です（`Crawlers` にクローラーを渡し、そのステージをハニーポットより前に配置してください）。

## トラップの管理 {#managing-the-traps}

トラップを入れ替えるには、新しいファイルを書き出してフロントエンドを再ビルドし、両方を同時にデプロイします。ステージは、新規作成または編集されたトラップファイルを次のリクエスト時に読み込みます。すべてのサーバーが同じトラップを持つよう、ファイルはデプロイ物に含めてください。

## 関連項目 {#see-also}

- [スキャナープローブ](scanner-probes.md)：スキャナーを BAN するもう一つのステージ。
- [仕組み](how-it-works.md#bans)。
