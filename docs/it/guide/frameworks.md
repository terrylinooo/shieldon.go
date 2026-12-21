# Framework {#frameworks}

[Tutta la documentazione](README.md)

`middleware.New` restituisce un semplice `func(http.Handler) http.Handler`, quindi si integra in qualsiasi router che accetti middleware standard e negli altri tramite i rispettivi adapter. Questo modulo non dipende da nessuno di essi; gli esempi seguenti usano l'API di ciascun framework. In ogni caso, crea `shield` una sola volta, all'avvio, come mostrato in [Il middleware](middleware.md):

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Esegui Shieldon prima degli altri middleware che svolgono lavoro effettivo (la lettura della sessione dal database, l'autenticazione, il rendering), ma dopo il middleware che recupera dai panic e dopo il tuo middleware di sessione quando i filtri di sessione hanno bisogno del suo cookie. Non mettere davanti a Shieldon un middleware per l'«IP reale»; passagli invece i tuoi proxy ([Dietro una CDN o un load balancer](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Per proteggere solo alcune route, avvolgi i relativi handler: `mux.Handle("GET /shop/", shield(shopHandler))`. Le sonde degli scanner e le trappole dell'honeypot sono richieste verso percorsi che non servi, quindi avvolgi l'intero mux quando usi le [sonde](scanner-probes.md) o l'[honeypot](honeypot.md).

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

`r.Use` accetta il middleware così com'è. Sia Chi sia questo modulo chiamano un package `middleware`, quindi importa quello di Chi con un altro nome (`chimw` nell'esempio). `chimw.RealIP` di Chi riscrive `r.RemoteAddr` a partire da header che qualsiasi client può inviare: non metterlo davanti a Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla esegue i middleware di `r.Use` solo sulle richieste che corrispondono a una route, quindi le sonde verso percorsi che non servi non lo raggiungono mai. Per intercettare anche quelle, avvolgi invece il router: `http.ListenAndServe(":8080", shield(r))`.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` trasforma un middleware standard in uno di Echo. Echo ricava l'indirizzo del client a modo suo (`IPExtractor`) per `c.RealIP()`; Shieldon lo legge da `r.RemoteAddr` e dai proxy attendibili che gli indichi, quindi configura entrambi allo stesso modo.

## Gin {#gin}

In Gin un middleware è un `gin.HandlerFunc`; bastano poche righe per adattarne uno standard:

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

Quando Shieldon blocca una richiesta, scrive direttamente la risposta e la catena viene interrotta; quando la lascia passare, il resto della catena di Gin viene eseguito al suo interno, quindi gli avvisi differiti vengono inviati dopo il tuo handler. Funziona anche `gin.WrapH(shield(handler))`, per una singola route il cui handler è standard. I middleware aggiunti con `r.Use` sull'engine vengono eseguiti anche per i percorsi senza corrispondenza, quindi le sonde e le trappole dell'honeypot li raggiungono.

## Fiber {#fiber}

Fiber si basa su fasthttp, non su `net/http`. Il suo adaptor converte un middleware standard:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

L'adaptor copia ogni richiesta in una `http.Request`, il che costa una o due allocazioni per richiesta, e imposta `RemoteAddr` a partire dalla connessione; verifica che l'indirizzo del client arrivi a Shieldon come previsto dietro i tuoi proxy.

## Altri router {#other-routers}

Qualsiasi router che sia un `http.Handler` (httprouter, Gorilla, quello di Beego, quello di Buffalo...) può essere avvolto per intero: `shield(router)`. È anche il modo per assicurarsi che ogni richiesta, instradata o meno, passi attraverso il firewall.
