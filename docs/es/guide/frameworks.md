# Frameworks {#frameworks}

[Toda la documentación](README.md)

`middleware.New` devuelve un simple `func(http.Handler) http.Handler`, así que se conecta a cualquier router que acepte middleware estándar, y a los demás mediante sus propios adaptadores. Este módulo no depende de ninguno de ellos; los fragmentos siguientes usan la API propia de cada framework. En todos los casos, construye `shield` una sola vez, al arrancar, como se muestra en [El middleware](middleware.md):

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Ejecuta Shieldon antes que el resto de tu middleware que hace trabajo real (la lectura de la sesión en base de datos, la autenticación, el renderizado), pero después del middleware que se recupera de los panics y después de tu middleware de sesión cuando los filtros de sesión necesitan su cookie. No pongas un middleware de «IP real» delante de él; pásale tus proxies en su lugar ([Detrás de un CDN o un balanceador de carga](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Para proteger solo algunas rutas, envuelve esos handlers: `mux.Handle("GET /shop/", shield(shopHandler))`. Las sondas de escáner y las trampas del honeypot son peticiones a rutas que no sirves, así que envuelve el mux completo cuando uses las [sondas](scanner-probes.md) o el [honeypot](honeypot.md).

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

`r.Use` acepta el middleware tal cual. Tanto chi como este módulo tienen un paquete llamado `middleware`, así que importa el de chi con otro nombre (`chimw` arriba). El `chimw.RealIP` de Chi reescribe `r.RemoteAddr` a partir de cabeceras que cualquier cliente puede enviar: no lo pongas delante de Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla ejecuta el middleware de `r.Use` solo en las peticiones que coinciden con una ruta, por lo que las sondas a rutas que no sirves nunca llegan a él. Envuelve el router en su lugar, `http.ListenAndServe(":8080", shield(r))`, para verlas también.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` convierte un middleware estándar en uno de Echo. Echo obtiene la dirección del cliente a su manera (`IPExtractor`) para `c.RealIP()`; Shieldon la lee de `r.RemoteAddr` y de los proxies de confianza que le indiques, así que configura ambos de la misma forma.

## Gin {#gin}

El middleware de Gin es un `gin.HandlerFunc`; unas pocas líneas adaptan uno estándar:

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

Cuando Shieldon bloquea una petición, escribe la respuesta por sí mismo y la cadena se interrumpe; cuando la deja pasar, el resto de la cadena de Gin se ejecuta dentro de él, de modo que las alertas diferidas se envían después de tu handler. `gin.WrapH(shield(handler))` también funciona, para una sola ruta cuyo handler sea estándar. El middleware añadido con `r.Use` sobre el engine se ejecuta también para las rutas sin coincidencia, así que las sondas y las trampas del honeypot llegan a él.

## Fiber {#fiber}

Fiber funciona sobre fasthttp, no sobre `net/http`. Su adaptador convierte un middleware estándar:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

El adaptador copia cada petición en un `http.Request`, lo que cuesta una o dos asignaciones de memoria por petición, y establece `RemoteAddr` a partir de la conexión; comprueba que la dirección del cliente llega a Shieldon como esperas detrás de tus proxies.

## Otros routers {#other-routers}

Cualquier router que sea un `http.Handler` (httprouter, Gorilla, el de Beego, el de Buffalo...) puede envolverse por completo: `shield(router)`. Esa es también la forma de asegurarte de que todas las peticiones, tengan ruta o no, pasen por el firewall.
