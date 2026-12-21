<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <strong>Español</strong> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Un firewall de aplicaciones web (WAF) para Go: un middleware para `net/http` sin dependencias fuera de la biblioteca estándar.

Shieldon examina cada petición antes que tu handler. Deniega las direcciones y los rastreadores que no quieres, verifica los motores de búsqueda mediante DNS, cuenta lo rápido y lo extraño que navega cada cliente y muestra un CAPTCHA a los que parecen scripts. Un visitante que lo resuelve sigue navegando; un script que insiste puede quedar bloqueado de forma definitiva, y los bloqueos permanentes pueden enviarse a tu firewall perimetral.

Este módulo es la versión para Go de [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, la parte del proyecto PHP independiente de cualquier framework: las mismas reglas de detección, los mismos valores predeterminados y umbrales, y las mismas tablas de base de datos, de modo que un servicio PHP y uno Go pueden compartirlas. El middleware funciona tal cual con `net/http`, Chi y Gorilla, y con Gin, Echo y Fiber a través de sus adaptadores.

## Cómo defiende

![Capas de Shieldon: las peticiones pasan por la lista de bloqueo perimetral (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) que descarta a los clientes bloqueados, y después por el middleware de firewall y el pipeline de inspección de tu aplicación Go, que devuelve allow, deny 403, challenge CAPTCHA o queue 503; los bloqueos que caducan permanecen en la aplicación, mientras que los bloqueos permanentes (por escalado, desactivado por defecto) y los bloqueos manuales se envían al perímetro.](../docs/images/layers.svg)

Cada petición recorre un pipeline de etapas dentro de tu aplicación. Las reglas deciden a partir de la apariencia de la petición; los filtros, a partir del comportamiento del cliente. Un cliente sospechoso recibe un CAPTCHA y un bloqueo temporal; uno que insiste puede quedar bloqueado de forma definitiva, y los bloqueos permanentes se envían a tu firewall perimetral, de modo que el cliente se descarta antes de llegar a tus servidores. Consulta [Cómo funciona](https://terrylinooo.github.io/shieldon.go/es/guide/how-it-works.html).

## Características

- **[Reglas](https://terrylinooo.github.io/shieldon.go/es/guide/how-it-works.html#rules)**: listas de permitidos y de denegados por IP, bloqueos almacenados, agentes de usuario, cabeceras y DNS inverso.
- **[Rastreadores de confianza](https://terrylinooo.github.io/shieldon.go/es/guide/how-it-works.html#rules)**: Google, Bing y otros, verificados mediante DNS; se deniega a los impostores.
- **[Filtros de comportamiento](https://terrylinooo.github.io/shieldon.go/es/guide/how-it-works.html#filters)**: tasas de peticiones, una cookie de JavaScript, el referer, sesiones por cliente y visitantes en línea.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/es/guide/captcha.html)**: una imagen, una prueba de trabajo o un rompecabezas deslizante sin terceros, o bien reCAPTCHA y Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/es/guide/honeypot.html)**: URL señuelo ocultas en tu JavaScript bloquean a los escáneres que las solicitan.
- **[Sondas de escáneres](https://terrylinooo.github.io/shieldon.go/es/guide/scanner-probes.html)**: se deniegan `/.env`, `/wp-login.php` y las demás rutas que prueban los escáneres, y se bloquea al escáner que insiste.
- **[Componentes de reglas](https://terrylinooo.github.io/shieldon.go/es/guide/rule-components.html)**: reordena las etapas y actívalas o desactívalas en tiempo de ejecución, con comprobación del orden, y crea reglas sin escribir código.
- **[Firewalls perimetrales](https://terrylinooo.github.io/shieldon.go/es/guide/edge-firewalls.html)**: los bloqueos permanentes se envían a Cloudflare, AWS WAF, Google Cloud Armor o Azure WAF, sin ningún SDK de la nube.
- **[Alertas](https://terrylinooo.github.io/shieldon.go/es/guide/alerts.html)**: Slack, Discord y Telegram, con protección contra inundaciones, enviadas después de la respuesta.
- **[Ajustes y acciones en tiempo de ejecución](https://terrylinooo.github.io/shieldon.go/es/guide/configuration.html)**: bloquea, permite y desbloquea direcciones, cambia los límites y reordena las etapas mientras el sitio está en marcha.
- **[Almacenamiento](https://terrylinooo.github.io/shieldon.go/es/guide/storage.html)**: MySQL, PostgreSQL o SQLite a través de `database/sql`, cualquier caché para los contadores, o memoria para un único proceso; [varios servidores](https://terrylinooo.github.io/shieldon.go/es/guide/several-servers.html) pueden compartirlos.
- **[Frameworks](https://terrylinooo.github.io/shieldon.go/es/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin y Fiber.

## Requisitos

- Go 1.24 o posterior.
- Ningún módulo de terceros. Los almacenes SQL necesitan un driver de `database/sql` que importas tú mismo (por ejemplo, `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` o `github.com/jackc/pgx/v5/stdlib`).

En [Instalación](https://terrylinooo.github.io/shieldon.go/es/guide/installation.html#requirements) encontrarás los detalles.

## Inicio rápido

Instala el módulo:

```sh
go get github.com/terrylinooo/shieldon.go
```

Crea las etapas y el firewall una sola vez, al arrancar, y envuelve todo tu router con el middleware:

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

Detrás de un CDN o un balanceador de carga, pasa un `Options.Visitors` creado con `httpx.NewVisitorFactory` (tus proxies) o con `httpx.ForEdge` (Cloudflare, AWS, Google, Azure); de lo contrario, todos los visitantes aparecen con la dirección del proxy y el propio proxy acaba bloqueado. Consulta [Instalación](https://terrylinooo.github.io/shieldon.go/es/guide/installation.html#behind-a-cdn-or-a-load-balancer). Programa la limpieza de los bloqueos y contadores caducados desde una tarea periódica; consulta [Almacenamiento](https://terrylinooo.github.io/shieldon.go/es/guide/storage.html#scheduled-clean-up).

## Documentación

El [índice de la documentación](https://terrylinooo.github.io/shieldon.go/es/guide/) describe cada guía. La referencia de la API está en [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Primeros pasos**: [Instalación](https://terrylinooo.github.io/shieldon.go/es/guide/installation.html), [Cómo funciona](https://terrylinooo.github.io/shieldon.go/es/guide/how-it-works.html), [Configuración](https://terrylinooo.github.io/shieldon.go/es/guide/configuration.html), [El middleware](https://terrylinooo.github.io/shieldon.go/es/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/es/guide/frameworks.html).
- **Protección**: [Componentes de reglas](https://terrylinooo.github.io/shieldon.go/es/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/es/guide/honeypot.html), [Sondas de escáneres](https://terrylinooo.github.io/shieldon.go/es/guide/scanner-probes.html), [Bloquear peticiones dirigidas a otros sitios](https://terrylinooo.github.io/shieldon.go/es/guide/cross-site-bans.html), [La cookie de JavaScript](https://terrylinooo.github.io/shieldon.go/es/guide/javascript-cookie.html), [Drivers de CAPTCHA](https://terrylinooo.github.io/shieldon.go/es/guide/captcha.html).
- **Operaciones**: [Alertas](https://terrylinooo.github.io/shieldon.go/es/guide/alerts.html), [Firewalls perimetrales](https://terrylinooo.github.io/shieldon.go/es/guide/edge-firewalls.html), [Almacenamiento](https://terrylinooo.github.io/shieldon.go/es/guide/storage.html), [Ejecución en varios servidores](https://terrylinooo.github.io/shieldon.go/es/guide/several-servers.html), [Limitaciones conocidas](https://terrylinooo.github.io/shieldon.go/es/guide/known-limitations.html).
- **Más allá del middleware**: [Extensión](https://terrylinooo.github.io/shieldon.go/es/guide/extending.html), [Sin el middleware](https://terrylinooo.github.io/shieldon.go/es/guide/without-middleware.html).
- **La versión para Go**: [PORTING.md](../PORTING.md) relaciona cada archivo PHP con su equivalente en Go y enumera todas las diferencias intencionadas respecto a PHP.

## También disponible para

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), el original, con integración para Laravel y un panel de administración ([documentación](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Desarrollo

```sh
scripts/check.sh
```

ejecuta todas las comprobaciones: gofmt, go vet, staticcheck, la prueba de arquitectura, la batería de pruebas con `-race` y una verificación de cobertura de sentencias del 100,0 %. Debe superarse antes de incorporar cualquier cambio. La versión de la toolchain está fijada en `mise.toml`. [CHANGELOG.md](../CHANGELOG.md) recoge los cambios de cada versión.

## Autor

Creado por **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Español)](https://terryl.in/es/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Licencia

MIT
