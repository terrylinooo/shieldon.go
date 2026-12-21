# フレームワーク {#frameworks}

[すべてのドキュメント](README.md)

`middleware.New` はごく普通の `func(http.Handler) http.Handler` を返すため、標準のミドルウェアを受け付けるルーターにはそのまま組み込めます。それ以外のルーターにも、各ルーターのアダプターを介して組み込めます。このモジュールはどのフレームワークにも依存しておらず、以下のコード例ではそれぞれのフレームワーク自身の API を使用しています。いずれの場合も、[ミドルウェア](middleware.md)で示しているとおり、`shield` は起動時に一度だけ構築してください：

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Shieldon は、実際の処理を行うほかのミドルウェア（セッションのデータベース読み込み、認証、レンダリングなど）より前に実行してください。ただし、パニックから復帰するミドルウェアよりは後に、またセッションフィルターがセッション Cookie を必要とする場合はセッションミドルウェアよりも後に配置します。「実際の IP アドレス」を取得するミドルウェアを Shieldon の前段に置かないでください。代わりに、使用しているプロキシを Shieldon に指定します（[CDN やロードバランサーの背後で](middleware.md#behind-a-cdn-or-a-load-balancer)を参照）。

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

一部のルートだけを保護したい場合は、対象のハンドラーをラップします：`mux.Handle("GET /shop/", shield(shopHandler))`。スキャナープローブやハニーポットのトラップは、提供していないパスへのリクエストです。そのため、[スキャナープローブ](scanner-probes.md)や[ハニーポット](honeypot.md)を使用する場合は mux 全体をラップしてください。

## Chi {#chi}

```go
import (
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware" // chi's, beside Shieldon's middleware
)

r := chi.NewRouter()
r.Use(chimw.Recoverer)
r.Use(shield)
r.Get("/", home)
```

`r.Use` はミドルウェアをそのまま受け付けます。chi とこのモジュールはどちらも `middleware` という名前のパッケージを持つため、chi のパッケージは別名でインポートしてください（上の例では `chimw`）。Chi の `chimw.RealIP` は、どのクライアントでも送信できるヘッダーをもとに `r.RemoteAddr` を書き換えます。Shieldon の前段には置かないでください。

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla は、`r.Use` で登録したミドルウェアをルートに一致したリクエストに対してのみ実行します。そのため、提供していないパスへのプローブはミドルウェアに届きません。こうしたリクエストも検査するには、代わりにルーター全体をラップしてください：`http.ListenAndServe(":8080", shield(r))`。

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` は標準のミドルウェアを Echo のミドルウェアに変換します。Echo は `c.RealIP()` のためにクライアントのアドレスを独自の方法（`IPExtractor`）で読み取ります。一方、Shieldon は `r.RemoteAddr` と指定された信頼済みプロキシからアドレスを読み取るため、両者の設定をそろえてください。

## Gin {#gin}

Gin のミドルウェアは `gin.HandlerFunc` です。数行のコードで標準のミドルウェアを適合させられます：

```go
// wrap runs a net/http middleware as Gin middleware: the request goes on
// down Gin's chain only when the middleware calls the handler it wraps.
func wrap(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false
		mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			passed = true
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		if !passed {
			c.Abort()
		}
	}
}

r := gin.New()
r.Use(gin.Recovery(), wrap(shield))
r.GET("/", home)
```

Shieldon がリクエストをブロックした場合は、Shieldon 自身がレスポンスを書き込み、チェーンは中断されます。リクエストを通過させた場合は、Gin の残りのチェーンが Shieldon の内側で実行されるため、遅延送信されるアラートはハンドラーの後に送信されます。ハンドラーが標準のハンドラーである単一のルートには、`gin.WrapH(shield(handler))` も使用できます。エンジンに `r.Use` で追加したミドルウェアは一致しないパスに対しても実行されるため、プローブやハニーポットのトラップも届きます。

## Fiber {#fiber}

Fiber は `net/http` ではなく fasthttp 上で動作します。Fiber のアダプターを使うと標準のミドルウェアを変換できます：

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

このアダプターは各リクエストを `http.Request` にコピーするため、リクエストごとに 1〜2 回のメモリ割り当てが発生します。また、`RemoteAddr` は接続から設定されます。プロキシの背後で、クライアントのアドレスが想定どおりに Shieldon へ届いているか確認してください。

## その他のルーター {#other-routers}

`http.Handler` であるルーター（httprouter、Gorilla、Beego や Buffalo のルーターなど）は、`shield(router)` のように全体をラップできます。これは、ルーティングされるかどうかにかかわらず、すべてのリクエストを確実にファイアウォールに通す方法でもあります。
