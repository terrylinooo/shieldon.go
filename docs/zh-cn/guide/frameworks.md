# 框架集成 {#frameworks}

[全部文档](README.md)

`middleware.New` 返回的是一个普通的 `func(http.Handler) http.Handler`，因此可以直接接入任何支持标准中间件的路由器；其他路由器则可借助各自的适配器接入。本模块不依赖其中任何一个框架；下文的代码片段使用的都是各框架自身的 API。无论使用哪种框架，都应按照[中间件](middleware.md)一文所示，在启动时一次性构建好 `shield`：

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

请让 Shieldon 先于其他执行实际工作的中间件运行（例如读取数据库的会话、身份验证、页面渲染），但要放在用于从 panic 中恢复的中间件之后；如果会话过滤器需要读取会话 Cookie，还应放在会话中间件之后。不要在它前面放置“真实 IP”类中间件，而应把你的代理告诉 Shieldon（参阅[部署在 CDN 或负载均衡器之后](middleware.md#behind-a-cdn-or-a-load-balancer)）。

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

如果只想保护部分路由，可以单独包装这些处理器：`mux.Handle("GET /shop/", shield(shopHandler))`。扫描器探测和蜜罐陷阱针对的都是你并未提供服务的路径，因此在使用[扫描器探测](scanner-probes.md)或[蜜罐](honeypot.md)时，请包装整个 mux。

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

`r.Use` 可以直接接收该中间件。chi 和本模块都有一个名为 `middleware` 的包，因此请以其他名称导入 chi 的包（如上例中的 `chimw`）。Chi 的 `chimw.RealIP` 会根据任何客户端都能发送的请求头改写 `r.RemoteAddr`：请不要把它放在 Shieldon 前面。

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla 只会对匹配到路由的请求运行 `r.Use` 注册的中间件，因此针对你未提供服务路径的探测永远不会到达 Shieldon。若想同样捕获这些请求，请改为包装整个路由器：`http.ListenAndServe(":8080", shield(r))`。

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` 可将标准中间件转换为 Echo 中间件。Echo 通过自己的方式（`IPExtractor`）读取客户端地址以供 `c.RealIP()` 使用；而 Shieldon 则从 `r.RemoteAddr` 以及你提供的可信代理中读取，因此请让两者的配置保持一致。

## Gin {#gin}

Gin 的中间件是 `gin.HandlerFunc`；只需几行代码即可适配标准中间件：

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

当 Shieldon 拦截请求时，它会自行写入响应并中止调用链；当它放行请求时，Gin 调用链的其余部分会在它内部运行，因此延迟发送的告警会在你的处理器执行之后才发出。对于处理器本身就是标准处理器的单个路由，也可以使用 `gin.WrapH(shield(handler))`。在 engine 上通过 `r.Use` 添加的中间件同样会对未匹配的路径运行，因此扫描器探测和蜜罐陷阱都能到达 Shieldon。

## Fiber {#fiber}

Fiber 基于 fasthttp 运行，而不是 `net/http`。它的 adaptor 可以转换标准中间件：

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

该 adaptor 会把每个请求复制为一个 `http.Request`，这会给每个请求带来一两次内存分配，并且它会根据连接设置 `RemoteAddr`；部署在代理之后时，请确认传递给 Shieldon 的客户端地址符合你的预期。

## 其他路由器 {#other-routers}

任何本身就是 `http.Handler` 的路由器（httprouter、Gorilla、Beego 的、Buffalo 的……）都可以整体包装：`shield(router)`。这也是确保每个请求（无论是否匹配路由）都经过防火墙的方法。
