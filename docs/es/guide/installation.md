# Instalación {#installation}

[Toda la documentación](README.md)

Esta página explica cómo instalar Shieldon en una aplicación Go: los requisitos, el módulo, sus tablas, el middleware alrededor de tu router, la dirección del cliente detrás de un CDN o un balanceador de carga, la limpieza programada, una comprobación rápida de que funciona y qué hacer después de una actualización.

## Requisitos {#requirements}

- Go 1.24 o posterior.
- Ningún módulo de terceros: Shieldon solo depende de la biblioteca estándar.
- Una base de datos para las reglas (bloqueos y autorizaciones), los contadores y los registros: MySQL (o MariaDB), PostgreSQL o SQLite, a través de `database/sql` y un driver que importas tú mismo, por ejemplo `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` o `github.com/jackc/pgx/v5/stdlib`. Un único proceso puede, en su lugar, guardarlo todo en memoria ([Almacenamiento](storage.md#in-memory)).
- En varios servidores, almacenes que todos los servidores compartan; consulta [Ejecución en varios servidores](several-servers.md).

## Instalar el módulo {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

La ruta de importación es `github.com/terrylinooo/shieldon.go`; su paquete raíz se llama `shieldon`. La referencia de la API está en [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Crear las tablas {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` crea las tablas con el prefijo de tabla que pases a `sqlstore.NewDatabase`. Ejecútalo durante la instalación y de nuevo después de cada actualización: añade lo que falta y no toca el resto. Las tablas son las del proyecto PHP, con los mismos nombres y columnas, de modo que un servicio PHP y otro en Go pueden compartirlas. `Schema.Statements()` devuelve el SQL, por si usas tu propia herramienta de migraciones.

## Proteger tus rutas {#protect-your-routes}

Crea los almacenes, las etapas y el firewall una sola vez, al arrancar, y envuelve todo tu router con el middleware:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

- El pipeline ejecuta las etapas en el orden en que las indicas: primero las reglas y después los filtros. [Cómo funciona](how-it-works.md#the-inspection-pipeline) enumera todas las etapas en el orden en que las incluye el proyecto PHP, y [Configuración](configuration.md), las opciones de cada una.
- Aquí `127.0.0.1` está en la lista de permitidos por IP, así que las peticiones que envías desde la propia máquina nunca se inspeccionan más allá. Quítala para probar los límites en local.
- Envuelve el router completo, no rutas sueltas: las [sondas de escáner](scanner-probes.md) y el [honeypot](honeypot.md) capturan peticiones a rutas que ninguna ruta de tu aplicación sirve. [Frameworks](frameworks.md) muestra Chi, Gorilla, Echo, Gin y Fiber.
- El firewall falla de forma segura (fail-closed): cuando un almacén no está disponible, el visitante recibe un 503 ([El middleware](middleware.md#when-the-firewall-cannot-decide)).

## Detrás de un CDN o un balanceador de carga {#behind-a-cdn-or-a-load-balancer}

Por defecto, el cliente es `r.RemoteAddr`. Detrás de un proxy, todas las peticiones llegan desde el proxy, así que cada bloqueo recae sobre él y, con él, sobre todo el mundo. Antes de pasar a producción detrás de uno, pasa `Options.Visitors` creado con `httpx.NewVisitorFactory` (tus propios proxies) o `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[El middleware](middleware.md#behind-a-cdn-or-a-load-balancer) enumera cada servicio perimetral y la cabecera que lee.

## Programar la limpieza {#schedule-the-clean-up}

Los bloqueos caducados, los registros antiguos y los contadores caducados nunca se eliminan durante las peticiones. Ejecuta la limpieza desde una tarea programada, en un solo servidor, por ejemplo a diario:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` es `sqlstore.NewLogRepository(db)`; consulta [Almacenamiento](storage.md#scheduled-clean-up).

## Comprobar la instalación {#check-the-setup}

Arranca el programa sin `127.0.0.1` en la lista de permitidos y con un secreto en `SHIELDON_CAPTCHA_SECRET`, y envía seis peticiones en menos de un segundo:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Las cinco primeras responden `200`; la sexta recibe un `403` y la página del CAPTCHA, igual que todas las peticiones durante la hora siguiente, hasta que se resuelva el CAPTCHA en un navegador. La dirección figura en la tabla de reglas como bloqueo temporal.

## Después de actualizar Shieldon {#after-updating-shieldon}

Lee [CHANGELOG.md](../../../CHANGELOG.md) para conocer la versión y, a continuación, vuelve a ejecutar `sqlstore.NewSchema(db).Create(ctx)` (añade lo que necesite la nueva versión). Todos los servidores deben ejecutar la misma versión: comparten las tablas y los contadores.

## Consulta también {#see-also}

- [Cómo funciona](how-it-works.md): las etapas, los veredictos y los bloqueos.
- [El middleware](middleware.md): sus opciones, las sesiones y las páginas.
- [Configuración](configuration.md): las opciones de cada etapa y los ajustes en tiempo de ejecución.
