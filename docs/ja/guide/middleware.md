# ミドルウェア {#the-middleware}

[すべてのドキュメント](README.md)

パッケージ `github.com/terrylinooo/shieldon.go/middleware` は、任意の `net/http` ハンドラーの前段でファイアウォールを実行します。`middleware.New` は `func(http.Handler) http.Handler` を返します。これは Go のあらゆるルーターが受け付ける形です。[フレームワーク](frameworks.md)を参照してください。このページでは、ミドルウェアが各判定に対して行う処理、オプション、プロキシの背後にあるクライアントのアドレス、セッション、ページとその外観、そしてストアが停止したときの挙動について説明します。

- [動作](#what-it-does)
- [オプション](#options)
- [CDN やロードバランサーの背後で](#behind-a-cdn-or-a-load-balancer)
- [セッション](#sessions)
- [ページ](#the-pages)
- [ファイアウォールが判定できないとき](#when-the-firewall-cannot-decide)
- [レスポンス後のアラート](#alerts-after-the-response)

## 動作 {#what-it-does}

ファイアウォールは起動時に一度だけ構築し（完全なプログラム例は[インストール](installation.md#protect-your-routes)にあります）、ハンドラーをラップします：

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

ミドルウェアはリクエストごとに `Visitor` を構築し、それをファイアウォールに通して、判定に応じた処理を行います：

| 判定 | レスポンス |
|---|---|
| 許可（allow） | あなたのハンドラーがリクエストを処理します。 |
| チャレンジ（challenge） | 403 と、CAPTCHA のフォームを含むページ。フォームは同じ URL に POST されます。正解すると訪問者の一時的な BAN が解除され、カウントがリセットされて、元々リクエストした URL へリダイレクト（303）されます。不正解の場合は、その旨を表示してフォームを再表示します。 |
| 拒否（deny） | 403 とブロックページ。ブロックの終了時刻がある場合は `Retry-After` を付けます。 |
| キュー（queue） | 503 とブロックページ（「サイトが混雑しています」）。 |

CAPTCHA がない場合（`Options.Captcha` が nil）、チャレンジを受けた訪問者にはブロックページが表示されます。各ページは `Cache-Control: no-store` と `X-Content-Type-Options: nosniff` を付けて送信されます。

`Retry-After` は、判定の公開コンテキストに `retry_after`（`inspection.ContextRetryAfter`、任意の整数型）が含まれている場合は常に送信されます。期限付きの BAN はこの値を持つため、403 ページでも意図的に送信されます。一時的な BAN には終わりがあり、これはクライアントが「後でまた来る」ためにすでに標準で読み取っているヘッダーだからです。組み込みのオンライン訪問者数の上限（`filters.SessionLimitFilter`）は訪問者の順番のみを付けてキューに入れるため、その 503 には `Retry-After` が付きません。独自のキュー用ステージでは追加できます。内部の理由コード（`minutely_limit` など）は決して表示されません。表示すると、スクレイパーにどの制限に引っかかったかを教えてしまうためです。

## オプション {#options}

必須なのはファイアウォールだけです。ファイアウォールが nil の場合、または `Challenges` なしで CAPTCHA が指定された場合、`New` は `middleware.ErrInvalidOptions` をラップしたエラーを返します。

| オプション | デフォルト | 説明 |
|---|---|---|
| `Visitors` | 信頼済みプロキシなし | 訪問者を構築します。[後述](#behind-a-cdn-or-a-load-balancer)を参照してください。 |
| `SessionID` | セッションなし | セッションフィルター用に、リクエストのセッション ID を返します。 |
| `Captcha` | なし | チャレンジを受けた訪問者が解く CAPTCHA。[CAPTCHA ドライバー](captcha.md)を参照してください。 |
| `Challenges` | なし | 回答を検証する `middleware.ChallengeResolver`。`actions.NewResolveChallenge(...)`、またはそれをラップした独自の実装を指定します。`Captcha` を使う場合は必須です。 |
| `FormOptions` | 英語、nonce なし | リクエストごとの CAPTCHA の言語、ページの CSP nonce、翻訳テキスト。 |
| `Render` | `middleware.DefaultRender` | ブロックページとチャレンジページを書き出します。 |
| `Alerts` | なし | `alerts.DeferredAlerts`。リクエストの BAN アラートは、ハンドラーが戻ってレスポンスがフラッシュされた後に送信されます。 |
| `Skip` | なし | true を返したリクエストを検査せずに通します（ヘルスチェックや独自の管理ページなど）。 |
| `FailOpen` | false | 検査できないリクエストを通します。[後述](#when-the-firewall-cannot-decide)を参照してください。 |
| `MaxFormBytes` | 64 KiB | 読み取る回答ボディの最大サイズ。 |
| `Logger` | `slog.Default()` | ストア、CAPTCHA、ページなどで発生したエラーを受け取ります。 |

ミドルウェアは goroutine を起動せず、独自の状態も保持しません。カウント、BAN、使用済みの CAPTCHA トークンはステージに渡したストアに保存されるため、並行利用しても安全で、それらのストアを共有する複数のサーバーでも同じように動作します（[ストレージ](storage.md)）。

## CDN やロードバランサーの背後で {#behind-a-cdn-or-a-load-balancer}

デフォルトでは、クライアントは `r.RemoteAddr` です。プロキシの背後では、すべてのリクエストがプロキシから届くため、あらゆる BAN がプロキシに、ひいては全員に適用されてしまいます。どのプロキシを信頼するかをミドルウェアに指定してください：

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| エッジ | 読み取るヘッダー |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For`（CloudFront のオリジン向けアドレス範囲） |
| `TrustedEdgeGoogle` | `X-Forwarded-For`（ロードバランサー自身のアドレスを除く） |
| `TrustedEdgeAzure` | `X-Azure-SocketIP`（クライアントが書き込める `X-Azure-ClientIP` は決して使用しません） |

ヘッダーは接続が信頼済みのアドレスから来た場合にのみ読み取られるため、サーバーに直接到達したクライアントが自分のアドレスを自由に名乗ることはできません。同梱のものより新しいエッジのアドレス範囲を使うには、定期ジョブから `httpx.WriteEdgeRanges` で書き出し、`ranges := httpx.LoadEdgeRanges(edge, directory)` で読み込んで、`&ranges` を `ForEdge` の第 2 引数に渡します。詳しくは[エッジファイアウォール](edge-firewalls.md#the-real-client-ip-behind-an-edge)を参照してください。

ルーターの「実 IP」ミドルウェア（Chi の `middleware.RealIP` など）を Shieldon の前に置かないでください。どのクライアントでも送信できるヘッダーをもとに `r.RemoteAddr` を書き換えてしまいます。

## セッション {#sessions}

セッションフィルター（`filters.MultiSessionFilter`、`filters.SessionLimitFilter`）はセッション ID 単位でカウントします。セッションライブラリや Cookie からセッション ID を読み取る関数をミドルウェアに渡してください：

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

セッションミドルウェアが Cookie を設定する場合は、Shieldon のミドルウェアより前に実行する必要があります。セッションのないリクエストは毎回新しいセッションとしてカウントされるため、頻度フィルターをセッションフィルターの前に配置したままにしてください。

## ページ {#the-pages}

`DefaultRender` は `html/template` でシンプルな英語のページを書き出します。サイトの外観や言語に合わせるには、`RenderFunc` を渡します：

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

`Page` には、ステータス、判定、訪問者、`Retry`（直前の回答が不正解だった）、`RetryAfter`（秒数、または 0）、`Lang`、`Nonce`、そしてチャレンジページの場合は CAPTCHA の `Form` と `Styles` が含まれます：

- `Form` は `<form method="post">` の内側に、hidden の `middleware.ChallengeField`（`shieldon_challenge`）input と送信ボタンとともに配置します。これは CAPTCHA がエスケープ済みの HTML なので、`html/template` では `template.HTML(page.Form)` で変換します。
- `Styles`（スライダー用）は、ページの `<head>` 内の `<style>` に入れます。nonce がある場合は nonce も付けます（`template.CSS(page.Styles)`）。
- 訪問者に表示するのは `page.Verdict.VisibleContext()`（待ち時間やキューの順番）だけにしてください。`Context()` や `Detail()` はルールの内容を明かすおそれがあるため、決して表示しないでください。

`FormOptions` は、リクエストごとに CAPTCHA の言語（`zh_TW` などの `Locale`）、ページの CSP nonce、CAPTCHA のテキストを設定します。同じ言語と nonce はページにも渡されます。描画に失敗した場合はログに記録され、同じステータスのプレーンテキストのページに置き換えられます。

## ファイアウォールが判定できないとき {#when-the-firewall-cannot-decide}

リクエストを検査できない場合（データベースが停止している、訪問者を構築できないなど）、エラーがログに記録され、訪問者には 503 が返されます。PHP 版がエラーでリクエストを止めるのと同様に、ファイアウォールはフェイルクローズ（遮断）します。`FailOpen: true` にすると、そうしたリクエストを代わりにハンドラーへ通します。ストアの障害中もサイトを稼働し続けられますが、その間は保護が一切働きません。

`FailOpen` はチャレンジには適用されません。CAPTCHA がフォームを描画できない場合や、回答の検証中にルールストアが失敗した場合は、`FailOpen` の設定にかかわらずログに記録され、503 が返されます。ここでフェイルオープン（通過）すると、チャレンジを受けた訪問者がチャレンジを素通りできてしまうためです。回答の検証中に CAPTCHA プロバイダー（reCAPTCHA、Turnstile）に到達できない場合は不正解として扱われ、訪問者には 403 とともにフォームが再表示されます。

## レスポンス後のアラート {#alerts-after-the-response}

`Options.Alerts` に、リスナーがファイアウォールのディスパッチャーに登録された `alerts.DeferredAlerts` を設定すると、リクエストの BAN アラートは保留され、ハンドラーが戻った後に送信されます。送信すべきアラートがあるリクエストでは、ミドルウェアがまずレスポンスをフラッシュするため、BAN の原因となったリクエストを送った訪問者は、Slack や Telegram が呼び出される前にページを受け取れます（PHP 版が `fastcgi_finish_request()` を呼び出すのも同じ理由です）。フラッシュできない `ResponseWriter`（`http.Flusher` を隠し、`Unwrap` を持たないラッパー）の背後では、クライアントは各チャネルへの送信が終わるまで待たされます。[アラート](alerts.md)を参照してください。

## 関連項目 {#see-also}

- [フレームワーク](frameworks.md)：Gin、Echo、Chi などでのミドルウェアの使い方。
- [ミドルウェアを使わない場合](without-middleware.md)：独自のハンドラーを書く方法。
- [仕組み](how-it-works.md)：ステージと判定。
