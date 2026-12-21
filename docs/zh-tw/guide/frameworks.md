# 框架 {#frameworks}

[所有文件](README.md)

`middleware.New` 回傳的是一個單純的 `func(http.Handler) http.Handler`，因此能直接接上任何接受標準中介軟體的路由器；其他路由器則可透過各自的轉接器接入。本模組不相依於其中任何一個框架；以下範例皆使用各框架自身的 API。無論使用哪一種框架，都請依照[中介軟體](middleware.md)一文所示，在程式啟動時建立一次 `shield`：

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

請將 Shieldon 放在其他實際執行工作的中介軟體（例如讀取資料庫的 Session、身分驗證、頁面渲染）之前，但要放在負責從 panic 復原的中介軟體之後；若 Session 過濾器需要使用 Session Cookie，也要放在 Session 中介軟體之後。請勿在它前方放置「真實 IP」類的中介軟體，而是將您的代理伺服器設定交給 Shieldon（請參閱[位於 CDN 或負載平衡器後方](middleware.md#behind-a-cdn-or-a-load-balancer)）。

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

若只想保護部分路由，請包覆那些 handler（處理器）：`mux.Handle("GET /shop/", shield(shopHandler))`。掃描器探測與誘捕陷阱都是針對您並未提供之路徑的請求，因此若使用[掃描器探測](scanner-probes.md)或[誘捕陷阱](honeypot.md)，請包覆整個 mux。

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

`r.Use` 可直接接受此中介軟體。由於 chi 與本模組都有名為 `middleware` 的套件，請以其他名稱匯入 chi 的套件（如上例中的 `chimw`）。Chi 的 `chimw.RealIP` 會依據任何用戶端都能送出的標頭改寫 `r.RemoteAddr`：請勿將它放在 Shieldon 前方。

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla 只會對符合路由的請求執行 `r.Use` 註冊的中介軟體，因此針對您並未提供之路徑的探測永遠不會抵達 Shieldon。若也要攔截這些請求，請改為包覆整個路由器：`http.ListenAndServe(":8080", shield(r))`。

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` 可將標準中介軟體轉換為 Echo 的中介軟體。Echo 會以自己的方式（`IPExtractor`）讀取用戶端位址，供 `c.RealIP()` 使用；Shieldon 則是從 `r.RemoteAddr` 以及您提供的受信任的代理伺服器取得位址，因此請讓兩者的設定保持一致。

## Gin {#gin}

Gin 的中介軟體是 `gin.HandlerFunc`；只要幾行程式碼就能轉接標準中介軟體：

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

當 Shieldon 攔截請求時，會自行寫出回應並中止處理鏈；當它放行請求時，Gin 處理鏈的其餘部分會在 Shieldon 內部執行，因此延後發送的警報會在您的 handler（處理器）執行完畢後才送出。若某個路由的 handler（處理器）本身就是標準的 handler，也可以使用 `gin.WrapH(shield(handler))`。在 engine 上以 `r.Use` 加入的中介軟體也會對未符合任何路由的路徑執行，因此掃描器探測與誘捕陷阱的請求都會經過它。

## Fiber {#fiber}

Fiber 建構於 fasthttp 之上，而非 `net/http`。它的 adaptor 可轉換標準中介軟體：

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

此 adaptor 會將每筆請求複製成一個 `http.Request`，每筆請求會因此多出一兩次記憶體配置，並且會依據連線設定 `RemoteAddr`；位於代理伺服器後方時，請確認用戶端位址是否如您預期般傳遞給 Shieldon。

## 其他路由器 {#other-routers}

任何本身就是 `http.Handler` 的路由器（httprouter、Gorilla、Beego 的路由器、Buffalo 的路由器……）都可以整個包覆起來：`shield(router)`。這也是確保每一筆請求（無論是否符合路由）都經過防火牆的方法。
