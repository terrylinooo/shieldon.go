# Frameworks {#frameworks}

[Toute la documentation](README.md)

`middleware.New` renvoie un simple `func(http.Handler) http.Handler` : il se branche donc sur tout routeur qui accepte un middleware standard, et sur les autres au moyen de leurs propres adaptateurs. Ce module ne dépend d'aucun d'entre eux ; les extraits ci-dessous utilisent l'API propre à chaque framework. Dans tous les cas, construisez `shield` une seule fois, au démarrage, comme le montre [Le middleware](middleware.md) :

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Exécutez Shieldon avant vos autres middlewares qui effectuent un vrai travail (la lecture en base de données d'une session, l'authentification, le rendu), mais après le middleware qui récupère les paniques, et après votre middleware de session lorsque les filtres de session ont besoin de son cookie. Ne placez pas de middleware « IP réelle » devant lui ; indiquez-lui plutôt vos proxys ([Derrière un CDN ou un répartiteur de charge](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Pour ne protéger que certaines routes, enveloppez les handlers (gestionnaires) concernés : `mux.Handle("GET /shop/", shield(shopHandler))`. Les sondes de scanners et les pièges du pot de miel sont des requêtes vers des chemins que vous ne servez pas : enveloppez donc le mux entier lorsque vous utilisez les [sondes](scanner-probes.md) ou le [pot de miel](honeypot.md).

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

`r.Use` accepte le middleware tel quel. Chi et ce module nomment tous deux un paquet `middleware` : importez donc celui de chi sous un autre nom (`chimw` ci-dessus). Le `chimw.RealIP` de Chi réécrit `r.RemoteAddr` à partir d'en-têtes que n'importe quel client peut envoyer : ne le placez pas devant Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla n'exécute les middlewares de `r.Use` que pour les requêtes qui correspondent à une route : les sondes visant des chemins que vous ne servez pas ne l'atteignent donc jamais. Enveloppez plutôt le routeur, `http.ListenAndServe(":8080", shield(r))`, pour les voir aussi.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` transforme un middleware standard en middleware Echo. Echo lit l'adresse du client à sa manière (`IPExtractor`) pour `c.RealIP()` ; Shieldon la lit dans `r.RemoteAddr` et d'après les proxys de confiance que vous lui indiquez : configurez donc les deux de la même façon.

## Gin {#gin}

Un middleware Gin est un `gin.HandlerFunc` ; quelques lignes suffisent pour adapter un middleware standard :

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

Lorsque Shieldon bloque une requête, il écrit lui-même la réponse et la chaîne est interrompue ; lorsqu'il la laisse passer, le reste de la chaîne de Gin s'exécute à l'intérieur de lui, si bien que les alertes différées sont envoyées après votre handler. `gin.WrapH(shield(handler))` fonctionne également, pour une route unique dont le handler est un handler standard. Les middlewares ajoutés avec `r.Use` sur le moteur s'exécutent aussi pour les chemins sans correspondance : les sondes et les pièges du pot de miel l'atteignent donc.

## Fiber {#fiber}

Fiber repose sur fasthttp, et non sur `net/http`. Son adaptateur convertit un middleware standard :

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

L'adaptateur copie chaque requête dans un `http.Request`, ce qui coûte une ou deux allocations par requête, et définit `RemoteAddr` à partir de la connexion ; vérifiez que l'adresse du client parvient à Shieldon comme vous l'attendez derrière vos proxys.

## Autres routeurs {#other-routers}

Tout routeur qui est un `http.Handler` (httprouter, Gorilla, celui de Beego, celui de Buffalo…) peut être enveloppé en entier : `shield(router)`. C'est aussi le moyen de garantir que chaque requête, routée ou non, passe par le pare-feu.
