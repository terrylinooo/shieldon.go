# Frameworks

[All documentation](README.md)

`middleware.New` returns a plain `func(http.Handler) http.Handler`, so it
plugs into any router that takes standard middleware, and into the others
through their own adapters. This module depends on none of them; the
snippets below use each framework's own API. In every case, build
`shield` once, at start-up, as [The middleware](middleware.md) shows:

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Run Shieldon before your other middleware that does real work (a
session's database read, authentication, rendering), but after
middleware that recovers from panics and after your session middleware
when the session filters need its cookie. Do not put a "real IP"
middleware in front of it; give it your proxies instead
([Behind a CDN or a load balancer](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

To protect some routes only, wrap those handlers:
`mux.Handle("GET /shop/", shield(shopHandler))`. Scanner probes and honeypot
traps are requests for paths you do not serve, so wrap the whole mux when
you use the [probes](scanner-probes.md) or the [honeypot](honeypot.md).

## Chi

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

`r.Use` takes the middleware as it is. Both chi and this module name a
package `middleware`, so import chi's under another name (`chimw`
above). Chi's `chimw.RealIP` rewrites
`r.RemoteAddr` from headers any client sends: leave it out in front of
Shieldon.

## Gorilla mux

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla runs `r.Use` middleware only on requests that match a route, so
probes for paths you do not serve never reach it. Wrap the router
instead, `http.ListenAndServe(":8080", shield(r))`, to see those too.

## Echo

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` turns a standard middleware into Echo's. Echo reads
the client's address its own way (`IPExtractor`) for `c.RealIP()`;
Shieldon reads it from `r.RemoteAddr` and the trusted proxies you give
it, so configure both alike.

## Gin

Gin's middleware is a `gin.HandlerFunc`; a few lines adapt a standard
one:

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

When Shieldon blocks a request it writes the response itself and the
chain is aborted; when it lets it through, the rest of Gin's chain runs
inside it, so deferred alerts are sent after your handler.
`gin.WrapH(shield(handler))` also works, for a single route whose
handler is a standard one. Middleware added with `r.Use` on the engine
runs for unmatched paths too, so probes and honeypot traps reach it.

## Fiber

Fiber runs on fasthttp, not `net/http`. Its adaptor converts a standard
middleware:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

The adaptor copies each request into an `http.Request`, which costs an
allocation or two per request, and sets `RemoteAddr` from the
connection; check that the client's address reaches Shieldon as you
expect behind your proxies.

## Other routers

Any router that is an `http.Handler` (httprouter, Gorilla, Beego's,
Buffalo's...) can be wrapped whole: `shield(router)`. That is also the
way to make sure every request, routed or not, goes through the
firewall.
