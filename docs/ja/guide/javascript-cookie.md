# JavaScript Cookie {#the-javascript-cookie}

[すべてのドキュメント](README.md)

`filters.CookieFilter` は、JavaScript を実行しないクライアントにチャレンジ（challenge）を出します。このページでは、フィルターの有効化、Cookie を設定するスクリプト、Cookie が付与されるリクエストの種類（AJAX、シングルページアプリ、別ホスト、API クライアント）、そしてこのフィルターでは防げないものについて説明します。PHP 版プロジェクトのデフォルトでは無効になっています。

## 有効にする {#turning-it-on}

1. フィルターを作成してパイプラインに追加します。他のフィルターと同様に、ルールより後に配置してください：

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. フィルターで保護するすべてのページの `<head>` 内で、独自のスクリプトより前に `cookieFilter.Script(nonce)` を出力します。`html/template` を使う場合は `template.HTML` として渡してください：

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   これにより、Cookie を 30 日間設定するインラインスクリプトが 1 つ出力されます：

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

以降、ブラウザーは同じホストへのすべてのリクエストに Cookie を付けて送信します。ページから発行される `fetch` や XHR の呼び出しも含まれるため、これらは通過します。Cookie のないリクエストはクライアントごとにカウントされます。初回訪問時にはまだ Cookie がないため、`Window` 秒（1 時間）以内であれば `Limit` 回（5 回）までは通過しますが、その次のリクエストにはチャレンジが出され、クライアントはチャレンジを受けた他の訪問者と同様に BAN されます。Cookie は `CookieConfig.Name` と `Value` で変更できます（英字、数字、`_`、`-` からなる単純なトークン）。

## AJAX と API {#ajax-and-apis}

重要なのはクライアントがスクリプトを実行したかどうかであり、リクエストが AJAX かどうかではありません：

| リクエスト | Cookie の有無 |
|---|---|
| スクリプトを出力したページからの `fetch` / XHR | あり（同じホストの場合）。 |
| 同じホスト上の、Go のコードで HTML をレンダリングしないシングルページアプリ | アプリ自身が Cookie を設定した場合のみ（後述）。 |
| 別ホスト上のフロントエンド（`app.example.com` から `api.example.com` を呼び出す場合など） | なし：Cookie はページのホストに対してのみ設定されます。 |
| curl、モバイルアプリ、Webhook、他のサーバー、API クライアント | なし。 |

Cookie のないクライアントは `Limit` 回のリクエスト後にチャレンジを受けてチャレンジページが返されますが、API クライアントはこれを解くことができません。ステージはミドルウェアが動作するすべてのリクエストに適用されるため、こうしたクライアント向けのルートには、Cookie フィルターを含まないパイプラインで構築した専用のファイアウォールを割り当ててください：

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Go でレンダリングしないフロントエンド {#a-front-end-not-rendered-by-go}

Go のコードで HTML をレンダリングしないフロントエンドでは、最初のリクエストを送る前に、`CookieConfig` の名前と値で同じ Cookie を設定します：

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## 防げないもの {#what-it-does-not-stop}

この Cookie は秘密情報を含まず、JavaScript から書き込むため `HttpOnly` にすることもできません。Cookie を手動で設定するボットは通過します。このフィルターはスクリプトを一切実行しないクライアントを除外するだけであり、すべてのクライアントは引き続き頻度フィルターでカウントされます。

## 関連項目 {#see-also}

- [仕組み](how-it-works.md#filters)：その他のフィルター。
- [CAPTCHA ドライバー](captcha.md)：チャレンジを受けたクライアントに表示される内容。
