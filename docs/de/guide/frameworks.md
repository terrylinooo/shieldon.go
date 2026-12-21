# Frameworks {#frameworks}

[Gesamte Dokumentation](README.md)

`middleware.New` liefert eine schlichte `func(http.Handler) http.Handler` zurück und lässt sich daher in jeden Router einbinden, der Standard-Middleware akzeptiert, in alle anderen über deren eigene Adapter. Dieses Modul hängt von keinem dieser Frameworks ab; die folgenden Beispiele verwenden jeweils die API des Frameworks selbst. In jedem Fall erstellen Sie `shield` einmalig beim Start, wie auf der Seite [Die Middleware](middleware.md) gezeigt:

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Lassen Sie Shieldon vor Ihrer übrigen Middleware laufen, die echte Arbeit verrichtet (das Lesen der Session aus der Datenbank, Authentifizierung, Rendering), aber nach der Middleware, die Panics abfängt, und nach Ihrer Session-Middleware, wenn die Session-Filter deren Cookie benötigen. Setzen Sie keine „Real-IP“-Middleware davor; übergeben Sie Shieldon stattdessen Ihre Proxys ([Hinter einem CDN oder Load Balancer](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Um nur einzelne Routen zu schützen, umhüllen Sie die betreffenden Handler: `mux.Handle("GET /shop/", shield(shopHandler))`. Scanner-Probes und Honeypot-Fallen sind Anfragen an Pfade, die Sie gar nicht ausliefern; umhüllen Sie daher den gesamten Mux, wenn Sie die [Scanner-Probes](scanner-probes.md) oder den [Honeypot](honeypot.md) verwenden.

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

`r.Use` übernimmt die Middleware unverändert. Sowohl Chi als auch dieses Modul nennen ein Paket `middleware`; importieren Sie das von Chi daher unter einem anderen Namen (oben `chimw`). `chimw.RealIP` von Chi überschreibt `r.RemoteAddr` anhand von Headern, die jeder Client senden kann: Lassen Sie es vor Shieldon weg.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla führt per `r.Use` eingebundene Middleware nur bei Anfragen aus, die zu einer Route passen; Probes auf Pfade, die Sie nicht ausliefern, erreichen sie daher nie. Umhüllen Sie stattdessen den Router mit `http.ListenAndServe(":8080", shield(r))`, damit auch diese Anfragen erfasst werden.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` wandelt eine Standard-Middleware in eine Echo-Middleware um. Echo ermittelt die Adresse des Clients für `c.RealIP()` auf eigene Weise (`IPExtractor`); Shieldon liest sie aus `r.RemoteAddr` und den vertrauenswürdigen Proxys, die Sie angeben. Konfigurieren Sie beides daher gleich.

## Gin {#gin}

Middleware ist in Gin eine `gin.HandlerFunc`; mit wenigen Zeilen lässt sich eine Standard-Middleware anpassen:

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

Blockiert Shieldon eine Anfrage, schreibt es die Antwort selbst, und die Kette wird abgebrochen; lässt es sie durch, läuft der Rest der Gin-Kette innerhalb von Shieldon, sodass zurückgestellte Benachrichtigungen erst nach Ihrem Handler versendet werden. Auch `gin.WrapH(shield(handler))` funktioniert, und zwar für eine einzelne Route, deren Handler ein Standard-Handler ist. Middleware, die mit `r.Use` an der Engine registriert wird, läuft auch für Pfade ohne passende Route, sodass Probes und Honeypot-Fallen sie erreichen.

## Fiber {#fiber}

Fiber läuft auf fasthttp, nicht auf `net/http`. Sein Adaptor konvertiert eine Standard-Middleware:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

Der Adaptor kopiert jede Anfrage in einen `http.Request`, was ein bis zwei Allokationen pro Anfrage kostet, und setzt `RemoteAddr` anhand der Verbindung. Prüfen Sie, ob die Adresse des Clients hinter Ihren Proxys so bei Shieldon ankommt, wie Sie es erwarten.

## Andere Router {#other-routers}

Jeder Router, der ein `http.Handler` ist (httprouter, Gorilla, die Router von Beego und Buffalo ...), lässt sich als Ganzes umhüllen: `shield(router)`. So stellen Sie auch sicher, dass jede Anfrage, ob einer Route zugeordnet oder nicht, die Firewall durchläuft.
