<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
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

Detrás de un CDN o un balanceador de carga, pasa un `Options.Visitors` creado con `httpx.NewVisitorFactory` (tus proxies) o con `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), o bien, con `setup`, el `Shieldon.Visitors` que construye `trusted_proxies`; de lo contrario, todos los visitantes aparecen con la dirección del proxy y el propio proxy acaba bloqueado. Consulta [Instalación](https://terrylinooo.github.io/shieldon.go/es/guide/installation.html#behind-a-cdn-or-a-load-balancer). Programa la limpieza de los bloqueos y contadores caducados desde una tarea periódica; consulta [Almacenamiento](https://terrylinooo.github.io/shieldon.go/es/guide/storage.html#scheduled-clean-up).

## Elegir el almacenamiento

El Inicio rápido crea cada almacén con su constructor y lo conecta a mano, y ese sigue siendo el camino para cualquier caso poco habitual. El paquete `setup`, en cambio, construye los mismos objetos a partir de una única configuración, como hace `config/shieldon.php` en el paquete PHP (`database.connection`, `counters.cache_store`): dónde están las tablas, dónde están los contadores y dónde guarda sus sesiones el panel de administración.

| Clave | Valores | Qué guarda |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | las reglas, los registros, los ajustes y el estado perimetral del firewall, y las cuentas y la política de autenticación en dos pasos del panel |
| `database.path` | un directorio | los archivos del driver `file` |
| `database.connection` | el `*sql.DB` de la aplicación (solo en código) | obligatorio para `sqlite`, `mysql` y `pgsql`: el módulo no incluye ningún driver SQL, así que la aplicación abre la base de datos con el que ella misma importa |
| `database.prefix` | `shieldon_` por defecto | el prefijo de las tablas SQL |
| `counters.driver` | `database` (por defecto), `cache`, `memory` | los contadores de los filtros, del CAPTCHA y de los inicios de sesión del panel; `cache` recibe `counters.cache`, un `contracts.Cache` (solo en código) |
| `panel.sessions.driver` | `database` (por defecto), `cache`, `memory` | las sesiones del panel; `cache` recibe `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | las opciones del panel |

`memory` lo guarda todo en el proceso: solo para pruebas y demos, porque un reinicio olvida todos los bloqueos, registros y cuentas (con él, los contadores y las sesiones también pasan a `memory` por defecto). `file` no necesita ningún driver: las cuentas y la política de autenticación en dos pasos del panel son archivos JSON en el directorio, y los contadores y las sesiones, una caché en archivos dentro de él; las reglas, los registros, los ajustes y el estado perimetral del firewall no tienen almacén en archivos y se quedan en memoria, así que dales una base de datos SQL cuando los bloqueos deban sobrevivir a un reinicio.

Qué driver conviene a cada despliegue:

| Despliegue | `database.driver` | Contadores y sesiones |
| --- | --- | --- |
| pruebas, demos | `memory` | `memory` (el valor por defecto con él) |
| un servidor | `file` (bloqueos y registros en memoria) o `sqlite` | `database` (por defecto) |
| varios servidores detrás de un balanceador de carga | `mysql` o `pgsql`, accesible desde todos los servidores | `database`, o `cache` sobre un Redis que comparten todos los servidores |

`file` y `sqlite` pertenecen a un solo host: con varios servidores, cada uno tendría sus propios bloqueos, registros, ajustes, contadores y sesiones (y, con `file`, sus propias cuentas). [Ejecución en varios servidores](https://terrylinooo.github.io/shieldon.go/es/guide/several-servers.html) explica qué más hay que compartir.

La configuración procede de JSON (`setup.LoadConfig`, claves en snake_case), del código (`setup.Config`, la única forma de pasar una conexión o una caché) o del entorno: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` y `SHIELDON_PANEL_SESSION_MINUTES`. Una clave que fija la configuración prevalece sobre su variable, y la variable sobre el valor por defecto (`cfg.WithEnv(os.Getenv)`): el código dice lo que dice y el despliegue dice el resto. `setup.Build` la valida indicando la clave errónea (`database.connection is required for driver mysql: ...`) y devuelve los almacenes, el Firewall y el panel construidos sobre ellos; nada es global. `Migrate` crea todas las tablas que necesitan, incluidas las del panel, y puede ejecutarse en cada despliegue. `database.prefix` solo da nombre a las tablas SQL, por lo que se rechaza con `memory` y `file`; un `SHIELDON_DB_PREFIX` vacío cuenta como no definido, así que la ausencia total de prefijo se indica en JSON (`"prefix": ""`) o en código. `panel.session_minutes` a 0 (o sin definir) equivale al valor por defecto, 30.

Un archivo SQLite, abierto con el driver de la aplicación:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### Las etapas que ejecuta el firewall

`Shieldon.Firewall()` ejecuta las etapas de `Config.Firewall.Stages` (solo en código), igual que el paquete PHP ejecuta `shieldon.stages`: en su orden y activadas, con el resto de las etapas integradas ofrecidas desactivadas y los componentes creados en el panel también desactivados, y con el orden y los interruptores que guarda la página Componentes de reglas del panel aplicados por encima. No se construye nada por adelantado:

- `pipeline.Builtin(pipeline.IDIP)` y los demás identificadores integrados los construye Shieldon a partir de los ajustes vigentes (`rules.ip.deny`, `filters.frequency.per_minute`, ...) y de los almacenes configurados, de modo que una etapa integrada que se activa en el panel funciona sin ningún código de la aplicación. Unas etapas `nil` equivalen a `pipeline.DefaultStages()`, las del paquete PHP: la regla de IP, las reglas almacenadas, los rastreadores de confianza, el honeypot, las sondas de escáneres, las reglas de user agent y de cabeceras y el filtro de frecuencia.
- `pipeline.Instance(stage)` es una etapa que ha construido la aplicación; `pipeline.Lazy((*GeoRule)(nil), factory)`, una que `factory` construye solo mientras está activada y que entretanto se describe por su tipo. `Overrides` (por identificador) construye una etapa integrada a la manera de la aplicación.
- `Traps` (el archivo de trampas del honeypot), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (las consultas DNS por minuto de los rastreadores de confianza y cuánto tiempo se recuerda un resultado), `HeaderDeny` y `Resolver` son lo que las etapas integradas necesitan además de los ajustes.

El firewall lee la disposición y los ajustes almacenados en cada petición (una lectura de la tabla de ajustes; los ajustes no se almacenan en caché) y solo vuelve a construir las etapas activadas cuando ha cambiado un ajuste o un componente activado: un interruptor que se cambia en el panel rige desde la siguiente petición, en todos los procesos que comparten la base de datos y sin reiniciar, y una etapa desactivada nunca se construye. Cada petición cuesta esa lectura, una lectura de los componentes activados (si hay alguno) y un SHA-256 de los ajustes como sello de versión; una petición que encuentra las etapas vigentes no toma ningún bloqueo, y las peticiones que se topan con una versión nueva esperan a su única construcción (una factory lenta de la aplicación las retiene mientras se ejecuta). La prueba en seco de la página Componentes de reglas construye las etapas que prueba igual que el firewall, así que llama a una factory de `pipeline.Lazy` en cada prueba: una factory no debe tener efectos sobre el mundo exterior.

El panel y el firewall comparten sus almacenes: los `Rules`, `Logs`, `Settings` y `EdgeState` de `Config.Panel.Firewall`, si se indican, sustituyen en todas partes a los configurados (los campos de `Shieldon`, el catálogo, el firewall), y `setup.Build` rechaza un `Panel.Firewall.Catalog` o un `Panel.Firewall.Pipeline` (pasa las etapas propias de la aplicación en `Config.Firewall.Stages`, con `pipeline.Instance` para una ya construida). Del mismo modo, `panel.New` lee los ajustes a través del cargador de su `Firewall.Catalog` y rechaza un `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` o `Firewall.Schema` distinto del del catálogo. (En esta versión preliminar, la página Componentes de reglas muestra, comprueba y prueba la disposición; el guardado llegará con los cambios desde el panel y, mientras tanto, `actions.ArrangePipeline` guarda una disposición como lo hará la página.) Por ahora, los componentes creados en el panel se guardan en memoria (`Config.Firewall.Components`, cualquier `components.Repository`): el almacén que comparten todos los servidores llegará con el editor de componentes del panel.

Un pipeline construido a mano (`inspection.NewInspectionPipeline`, el Inicio rápido) sigue funcionando tal como se construyó (con `shieldon.NewFirewall`, no con `Shieldon.Firewall`): el orden y los interruptores del panel no le llegan, y la página Sistema lo indica cuando se le pasa a `panel.New` (`panel.Firewall.Pipeline`, sin las `PanelOptions` de `setup`, que lo rechazan). El pipeline de un catálogo (`Shieldon.Pipeline()`) no es uno de ellos: pasa al panel su catálogo (`panel.Firewall.Catalog`), que es lo que hace `Shieldon.PanelOptions`.

MySQL con la conexión de la aplicación y el resto en un archivo JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Los contadores y las sesiones del panel en un Redis que comparten todos los servidores (cualquier `contracts.Cache`: Get, Set con un TTL, Delete), y las tablas en PostgreSQL:

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

Sin ningún driver SQL, el driver `file` solo con el entorno: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

La línea de comandos lee la misma configuración (`--config <file.json>` y las variables): `shieldon migrate` crea las tablas y `shieldon admin` gestiona las cuentas del panel allí donde las guarda la configuración. No enlaza ningún driver SQL, así que solo abre los drivers `memory` y `file`; para una base de datos SQL, ejecuta `setup.Command` desde un pequeño programa de la aplicación, que enlaza su driver y pasa la conexión:

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

Con `Config`, el comando no lee por sí mismo ninguna variable de entorno: pásale aquello a partir de lo cual se construye el servidor. En una terminal (`os.Stdin`), la contraseña se pide dos veces sin eco, como con `shieldon admin`; si llega por una tubería, es la primera línea.

## Panel de administración (versión preliminar)

El paquete `panel` sirve el panel de administración del paquete PHP: el mismo frontend de React (construido y compilado dentro del paquete, así que nunca necesitas Node) y, etapa a etapa, la misma API, tal como la describe [contracts/panel](../contracts/panel/README.md). Esta versión preliminar sirve las páginas, el inicio de sesión (una contraseña y después un código TOTP o un código de recuperación cuando la autenticación en dos pasos está activada, con la limitación de intentos de inicio de sesión del contrato), el modo sudo, la página Cuenta (la contraseña, la configuración de la autenticación en dos pasos y los códigos de recuperación) y, en modo lectura, las páginas Panel principal, Reglas, Registros, Registro de auditoría, Usuarios, Ajustes, Sistema, Firewalls perimetrales (con la lista de bloqueo de cada proveedor, su prueba de conexión y los rangos de las redes perimetrales) y Componentes de reglas (el pipeline, la comprobación del orden, una prueba en seco con una petición de ejemplo, las sondas de escáneres y su probador). Modificar reglas, ajustes, componentes y cuentas desde el panel, así como las demás páginas, llegará en las próximas etapas. Las páginas hablan de esta versión para Go, no del paquete PHP: su configuración y su código, sus variables `SHIELDON_*` y `shieldon migrate`, en los 15 idiomas ([PANEL.md](../PANEL.md), «The frontend's own words»); el servidor MCP y la API REST aún no forman parte de esta versión, y las páginas lo indican.

La página de inicio de sesión, mientras no existe el primer Owner, todavía muestra el comando del paquete PHP (`php artisan shieldon:admin create`), que escribe el propio frontend; el de esta versión es `shieldon admin create`, a continuación.

El panel tiene sus propias cuentas, guardadas en un archivo (`panel.FileAccountStore`), en la base de datos SQL de la aplicación (`panel.SQLAccountStore`, la tabla `shieldon_panel_users`) o en cualquier `panel.AccountStore`. Crea el primer Owner desde la línea de comandos, nunca desde la web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` establece una contraseña nueva, `reset-2fa` desactiva la autenticación en dos pasos y `list` muestra las cuentas; las cuentas están donde las guarda la configuración («Elegir el almacenamiento») o en el archivo de `--accounts`, que por defecto es `$SHIELDON_PANEL_ACCOUNTS`.) El método `Panel` de lo que devuelve `setup.Build` construye el panel sobre los almacenes configurados; a mano:

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Las páginas leen el firewall de `panel.Options.Firewall`: pásale los mismos `Rules`, `Logs`, `Settings` y `EdgeState` que usa el middleware, y el `Catalog` de las etapas que ejecuta el firewall, para que el panel muestre lo que hace el firewall y su orden e interruptores estén en vigor. Las `PanelOptions` de `setup.Build` rellenan a partir de la configuración los cuatro almacenes, el `Catalog` (`Shieldon.Catalog`, el que ejecuta `Shieldon.Firewall`) y el `Environment` (cada campo que la aplicación deja vacío; los `Environment.Checks` propios de la aplicación se ejecutan después de los de la configuración). `TrustedEdge` y los rangos del perímetro proceden de la fábrica de visitantes (`trusted_proxies`, `Shieldon.Visitors`), y `TrustedBots`, de la etapa de rastreadores de confianza que ejecuta el catálogo. El resto le corresponde a la aplicación, porque solo ella lo conoce: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

La página Sistema describe la instalación en términos de Go: la versión de Go y la plataforma, las variables de entorno `SHIELDON_*`, dónde se guarda cada tipo de dato y comprobaciones de estado (la base de datos responde, cada almacén se puede leer, las credenciales almacenadas se abren, el orden del pipeline, los firewalls perimetrales, un Owner puede iniciar sesión). El registro de auditoría guarda cada inicio de sesión y cada cambio de cuenta, en memoria (las 10000 entradas más recientes) o en la tabla `shieldon_panel_audit` (`panel.SQLAuditStore`, para un panel accesible desde Internet); `Prune(ctx, before)` borra las entradas anteriores.

Detrás de un proxy o un balanceador de carga, pasa al panel la fábrica de visitantes del middleware (`Options.Visitors`), para que la limitación de inicios de sesión y el último inicio de sesión vean la dirección del cliente. Con varios servidores, guarda las cuentas y las sesiones donde todos los servidores las vean, en la base de datos de la aplicación, y comparte los contadores (`Options.Counters`):

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` abre los drivers `file` y `memory` y los archivos de cuentas; para cuentas en SQL, ejecuta `setup.Command` (ver más arriba) o `panel.AdminCommand` sobre `SQLAccountStore` desde un programa que enlace tu driver. [PANEL.md](../PANEL.md) explica cómo se copia el frontend desde el repositorio PHP, cómo se construye y se comprueba, en qué se diferencia de PHP y cómo se reproducen los casos y las capturas de pantalla del contrato.

## Documentación

El [índice de la documentación](https://terrylinooo.github.io/shieldon.go/es/guide/) describe cada guía. La referencia de la API está en [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Primeros pasos**: [Instalación](https://terrylinooo.github.io/shieldon.go/es/guide/installation.html), [Cómo funciona](https://terrylinooo.github.io/shieldon.go/es/guide/how-it-works.html), [Configuración](https://terrylinooo.github.io/shieldon.go/es/guide/configuration.html), [El middleware](https://terrylinooo.github.io/shieldon.go/es/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/es/guide/frameworks.html).
- **Protección**: [Componentes de reglas](https://terrylinooo.github.io/shieldon.go/es/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/es/guide/honeypot.html), [Sondas de escáneres](https://terrylinooo.github.io/shieldon.go/es/guide/scanner-probes.html), [Bloquear peticiones dirigidas a otros sitios](https://terrylinooo.github.io/shieldon.go/es/guide/cross-site-bans.html), [La cookie de JavaScript](https://terrylinooo.github.io/shieldon.go/es/guide/javascript-cookie.html), [Drivers de CAPTCHA](https://terrylinooo.github.io/shieldon.go/es/guide/captcha.html).
- **Operaciones**: [Alertas](https://terrylinooo.github.io/shieldon.go/es/guide/alerts.html), [Firewalls perimetrales](https://terrylinooo.github.io/shieldon.go/es/guide/edge-firewalls.html), [Almacenamiento](https://terrylinooo.github.io/shieldon.go/es/guide/storage.html), [Ejecución en varios servidores](https://terrylinooo.github.io/shieldon.go/es/guide/several-servers.html), [Limitaciones conocidas](https://terrylinooo.github.io/shieldon.go/es/guide/known-limitations.html).
- **Más allá del middleware**: [Extensión](https://terrylinooo.github.io/shieldon.go/es/guide/extending.html), [Sin el middleware](https://terrylinooo.github.io/shieldon.go/es/guide/without-middleware.html).
- **La versión para Go**: [PORTING.md](../PORTING.md) relaciona cada archivo PHP con su equivalente en Go y enumera todas las diferencias intencionadas respecto a PHP; [PANEL.md](../PANEL.md) hace lo mismo con el panel de administración.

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
