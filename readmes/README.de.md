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
  <strong>Deutsch</strong> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Eine Web Application Firewall für Go: `net/http`-Middleware ohne Abhängigkeiten außerhalb der Standardbibliothek.

Shieldon prüft jede Anfrage, bevor Ihr Handler sie erhält. Es lehnt Adressen und Crawler ab, die Sie nicht haben wollen, verifiziert Suchmaschinen per DNS, zählt, wie schnell und wie auffällig jeder Client surft, und zeigt denjenigen ein CAPTCHA, die wie Skripte wirken. Ein Besucher, der es löst, surft einfach weiter. Ein Skript, das unablässig weiter Anfragen sendet, kann dauerhaft gesperrt werden, und die dauerhaften Sperren lassen sich an Ihre Edge-Firewall übertragen.

Dieses Modul ist die Go-Portierung von [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, dem Framework-unabhängigen Teil des PHP-Projekts. Es verwendet dieselben Erkennungsregeln, Standardwerte und Grenzwerte sowie dieselben Datenbanktabellen, sodass sich ein PHP- und ein Go-Dienst diese teilen können. Die Middleware funktioniert mit `net/http`, Chi und Gorilla ohne Anpassung, mit Gin, Echo und Fiber über deren Adapter.

## Wie Shieldon schützt

![Die Schutzebenen von Shieldon: Anfragen passieren zunächst die Edge-Sperrliste (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), die gesperrte Clients verwirft, danach die Firewall-Middleware und die Inspektions-Pipeline Ihrer Go-Anwendung mit den Ergebnissen allow, deny 403, challenge CAPTCHA oder queue 503. Ablaufende Sperren bleiben in der Anwendung, während dauerhafte Sperren (durch Eskalation, standardmäßig deaktiviert) und manuelle Sperren an den Edge weitergegeben werden.](../docs/images/layers.svg)

Jede Anfrage durchläuft in Ihrer Anwendung eine Pipeline aus Stufen. Regeln entscheiden anhand der Merkmale der Anfrage, Filter anhand des Client-Verhaltens. Ein verdächtiger Client erhält ein CAPTCHA und eine temporäre Sperre. Wer trotzdem weitermacht, kann dauerhaft gesperrt werden. Dauerhafte Sperren werden an Ihre Edge-Firewall übertragen, sodass der Client verworfen wird, bevor er Ihre Server erreicht. Siehe [Funktionsweise](https://terrylinooo.github.io/shieldon.go/de/guide/how-it-works.html).

## Funktionen

- **[Regeln](https://terrylinooo.github.io/shieldon.go/de/guide/how-it-works.html#rules)**: IP-Zulassungs- und Ablehnungslisten, gespeicherte Sperren, User-Agents, Header und Reverse-DNS.
- **[Vertrauenswürdige Crawler](https://terrylinooo.github.io/shieldon.go/de/guide/how-it-works.html#rules)**: Google, Bing und weitere werden per DNS verifiziert, Nachahmer werden abgelehnt.
- **[Verhaltensfilter](https://terrylinooo.github.io/shieldon.go/de/guide/how-it-works.html#filters)**: Anfrageraten, ein JavaScript-Cookie, der Referer, Sessions pro Client und gleichzeitig aktive Besucher.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/de/guide/captcha.html)**: ein Bild, Proof-of-Work oder ein Slider-Puzzle ohne Drittanbieter, alternativ reCAPTCHA und Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/de/guide/honeypot.html)**: In Ihrem JavaScript versteckte Köder-URLs sperren die Scanner, die sie aufrufen.
- **[Scanner-Probes](https://terrylinooo.github.io/shieldon.go/de/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` und die anderen Pfade, die Scanner ausprobieren, werden abgelehnt. Ein Scanner, der es weiter versucht, wird gesperrt.
- **[Regelkomponenten](https://terrylinooo.github.io/shieldon.go/de/guide/rule-components.html)**: Stufen zur Laufzeit neu anordnen und umschalten, mit Reihenfolgeprüfung, sowie Regeln ohne Code erstellen.
- **[Edge-Firewalls](https://terrylinooo.github.io/shieldon.go/de/guide/edge-firewalls.html)**: Dauerhafte Sperren werden an Cloudflare, AWS WAF, Google Cloud Armor oder Azure WAF übertragen, ganz ohne Cloud-SDK.
- **[Benachrichtigungen](https://terrylinooo.github.io/shieldon.go/de/guide/alerts.html)**: Slack, Discord und Telegram, mit Flood-Schutz. Benachrichtigungen werden erst nach der Antwort versendet.
- **[Laufzeiteinstellungen und Aktionen](https://terrylinooo.github.io/shieldon.go/de/guide/configuration.html)**: Adressen sperren, zulassen und entsperren, Limits ändern und die Stufen neu anordnen, während die Website läuft.
- **[Speicher](https://terrylinooo.github.io/shieldon.go/de/guide/storage.html)**: MySQL, PostgreSQL oder SQLite über `database/sql`, ein beliebiger Cache für die Zähler oder der Arbeitsspeicher für einen einzelnen Prozess. [Mehrere Server](https://terrylinooo.github.io/shieldon.go/de/guide/several-servers.html) können sich diesen Speicher teilen.
- **[Frameworks](https://terrylinooo.github.io/shieldon.go/de/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin und Fiber.

## Voraussetzungen

- Go 1.24 oder neuer.
- Keine Module von Drittanbietern. Die SQL-Stores benötigen einen `database/sql`-Treiber, den Sie selbst importieren (zum Beispiel `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` oder `github.com/jackc/pgx/v5/stdlib`).

Einzelheiten finden Sie unter [Installation](https://terrylinooo.github.io/shieldon.go/de/guide/installation.html#requirements).

## Schnellstart

Installieren Sie das Modul:

```sh
go get github.com/terrylinooo/shieldon.go
```

Erstellen Sie die Stufen und die Firewall einmalig beim Start und umschließen Sie Ihren gesamten Router mit der Middleware:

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

Hinter einem CDN oder Load Balancer übergeben Sie `Options.Visitors`, erstellt mit `httpx.NewVisitorFactory` (für Ihre eigenen Proxys) oder `httpx.ForEdge` (für Cloudflare, AWS, Google oder Azure), oder mit `setup` die `Shieldon.Visitors`, die `trusted_proxies` erstellt. Andernfalls erscheint jeder Besucher mit der Adresse des Proxys, und der Proxy selbst wird gesperrt. Siehe [Installation](https://terrylinooo.github.io/shieldon.go/de/guide/installation.html#behind-a-cdn-or-a-load-balancer). Planen Sie die Bereinigung abgelaufener Sperren und Zähler als regelmäßigen Job ein. Siehe [Speicher](https://terrylinooo.github.io/shieldon.go/de/guide/storage.html#scheduled-clean-up).

## Den Speicher wählen

Der Schnellstart erzeugt jeden Store einzeln und verdrahtet ihn von Hand; für ungewöhnliche Fälle bleibt das der richtige Weg. Das Paket `setup` baut dieselben Objekte stattdessen aus einer einzigen Konfiguration, so wie es `config/shieldon.php` im PHP-Paket tut (`database.connection`, `counters.cache_store`): wo die Tabellen liegen, wo die Zähler liegen und wo das Admin-Panel seine Sessions speichert.

| Schlüssel | Werte | Was er enthält |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | die Regeln, Logs, Einstellungen und den Edge-Zustand der Firewall sowie die Konten und die Zwei-Faktor-Richtlinie des Panels |
| `database.path` | ein Verzeichnis | die Dateien des Treibers `file` |
| `database.connection` | die `*sql.DB` der Anwendung (nur im Code) | Pflicht für `sqlite`, `mysql` und `pgsql`: Das Modul liefert keinen SQL-Treiber mit, daher öffnet die Anwendung die Datenbank mit dem Treiber, den sie selbst importiert |
| `database.prefix` | standardmäßig `shieldon_` | das Präfix der SQL-Tabellen |
| `counters.driver` | `database` (Standard), `cache`, `memory` | die Zähler der Filter, des CAPTCHAs und der Anmeldung am Panel; `cache` erwartet `counters.cache`, einen `contracts.Cache` (nur im Code) |
| `panel.sessions.driver` | `database` (Standard), `cache`, `memory` | die Sessions des Panels; `cache` erwartet `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | die Optionen des Panels |

`memory` hält alles im Prozess: nur für Tests und Demos, denn ein Neustart vergisst jede Sperre, jedes Log und jedes Konto (mit diesem Treiber stehen auch Zähler und Sessions standardmäßig auf `memory`). `file` braucht keinen Treiber: Die Konten und die Zwei-Faktor-Richtlinie des Panels sind JSON-Dateien im Verzeichnis, Zähler und Sessions ein Datei-Cache darin. Für die Regeln, Logs, Einstellungen und den Edge-Zustand der Firewall gibt es keinen Datei-Store, sie bleiben im Arbeitsspeicher. Geben Sie ihnen also eine SQL-Datenbank, wenn Sperren einen Neustart überdauern müssen.

Welcher Treiber zu welcher Bereitstellung passt:

| Bereitstellung | `database.driver` | Zähler und Sessions |
| --- | --- | --- |
| Tests, Demos | `memory` | `memory` (in diesem Fall der Standard) |
| ein Server | `file` (Sperren und Logs im Arbeitsspeicher) oder `sqlite` | `database` (Standard) |
| mehrere Server hinter einem Load Balancer | `mysql` oder `pgsql`, erreichbar für jeden Server | `database` oder `cache` über ein Redis, das alle Server teilen |

`file` und `sqlite` gehören zu einem einzigen Host: Bei mehreren Servern hätte jeder seine eigenen Sperren, Logs, Einstellungen, Zähler und Sessions (und mit `file` auch seine eigenen Konten). [Betrieb auf mehreren Servern](https://terrylinooo.github.io/shieldon.go/de/guide/several-servers.html) beschreibt, was sonst noch geteilt werden muss.

Die Konfiguration stammt aus JSON (`setup.LoadConfig`, Schlüssel in snake_case), aus dem Code (`setup.Config`, der einzige Weg, eine Verbindung oder einen Cache zu übergeben) oder aus der Umgebung: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` und `SHIELDON_PANEL_SESSION_MINUTES`. Ein Schlüssel, den die Konfiguration setzt, hat Vorrang vor seiner Variablen, die Variable wiederum vor dem Standardwert (`cfg.WithEnv(os.Getenv)`): Was der Code festlegt, gilt, den Rest bestimmt die Bereitstellung. `setup.Build` prüft die Konfiguration, nennt den fehlerhaften Schlüssel (`database.connection is required for driver mysql: ...`) und gibt die Stores sowie die darauf aufgebaute Firewall und das Panel zurück; nichts davon ist global. `Migrate` legt alle Tabellen an, die sie brauchen, die des Panels eingeschlossen, und kann bei jedem Deployment laufen. `database.prefix` benennt nur die SQL-Tabellen und wird deshalb bei `memory` und `file` abgelehnt; ein leeres `SHIELDON_DB_PREFIX` gilt als nicht gesetzt, ganz ohne Präfix arbeitet man also nur per JSON (`"prefix": ""`) oder im Code. `panel.session_minutes` gleich 0 (oder nicht gesetzt) bedeutet den Standardwert 30.

Eine SQLite-Datei, geöffnet mit dem Treiber der Anwendung:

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

### Die Stufen, die die Firewall ausführt

`Shieldon.Firewall()` führt die Stufen aus `Config.Firewall.Stages` (nur im Code) aus, so wie das PHP-Paket `shieldon.stages` ausführt: in ihrer Reihenfolge und eingeschaltet. Jede andere eingebaute Stufe wird ausgeschaltet mit angeboten, ebenso die im Panel gebauten Komponenten, und darüber liegen die Reihenfolge und die Schalter, die die Seite „Regelkomponenten“ des Panels speichert. Vorab wird nichts gebaut:

- `pipeline.Builtin(pipeline.IDIP)` und die anderen eingebauten IDs baut Shieldon aus den geltenden Einstellungen (`rules.ip.deny`, `filters.frequency.per_minute`, ...) und den konfigurierten Stores. Eine im Panel eingeschaltete eingebaute Stufe funktioniert daher ohne eine Zeile Code der Anwendung. `nil` als Stufen bedeutet `pipeline.DefaultStages()`, die des PHP-Pakets: die IP-Regel, die gespeicherten Regeln, die vertrauenswürdigen Crawler, der Honeypot, die Scanner-Probes, die User-Agent- und Header-Regeln und der Frequenzfilter.
- `pipeline.Instance(stage)` ist eine Stufe, die die Anwendung gebaut hat; `pipeline.Lazy((*GeoRule)(nil), factory)` eine, die `factory` nur baut, solange sie eingeschaltet ist, und die bis dahin durch ihren Typ beschrieben wird. Mit `Overrides` (nach ID) baut die Anwendung eine eingebaute Stufe auf ihre eigene Weise.
- `Traps` (die Fallendatei des Honeypots), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (die DNS-Abfragen der vertrauenswürdigen Crawler pro Minute und wie lange ein Ergebnis gemerkt wird), `HeaderDeny` und `Resolver` sind das, was die eingebauten Stufen über die Einstellungen hinaus brauchen.

Die Firewall liest das gespeicherte Layout und die Einstellungen bei jeder Anfrage (ein Lesezugriff auf die Einstellungstabelle; die Einstellungen werden nicht gecacht) und baut die eingeschalteten Stufen nur dann neu, wenn sich eine Einstellung oder eine eingeschaltete Komponente geändert hat: Ein im Panel umgelegter Schalter gilt ab der nächsten Anfrage in jedem Prozess, der die Datenbank teilt, ohne Neustart, und eine ausgeschaltete Stufe wird nie gebaut. Jede Anfrage kostet diesen Lesezugriff, einen Lesezugriff auf die eingeschalteten Komponenten (falls es welche gibt) und einen SHA-256 der Einstellungen als Versionsstempel. Eine Anfrage, die auf die geltenden Stufen trifft, nimmt keine Sperre; die Anfragen, die auf eine neue Version treffen, warten auf deren einzigen Build (eine langsame Factory der Anwendung hält sie so lange auf, wie sie läuft). Der Probelauf der Seite „Regelkomponenten“ baut die Stufen, die er ausprobiert, so wie die Firewall, und ruft deshalb bei jedem Versuch die Factory von `pipeline.Lazy` auf: Eine Factory darf nichts außerhalb bewirken.

Panel und Firewall teilen ihre Stores: `Rules`, `Logs`, `Settings` und `EdgeState` aus `Config.Panel.Firewall` ersetzen, sofern angegeben, die konfigurierten überall (in den Feldern von `Shieldon`, im Katalog, in der Firewall), und `setup.Build` lehnt einen `Panel.Firewall.Catalog` oder eine `Panel.Firewall.Pipeline` ab (geben Sie die eigenen Stufen der Anwendung in `Config.Firewall.Stages` an, eine bereits gebaute mit `pipeline.Instance`). Ebenso liest `panel.New` die Einstellungen über den Loader seines `Firewall.Catalog` und lehnt `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` oder `Firewall.Schema` ab, die nicht die des Katalogs sind. (Die Seite „Regelkomponenten“ dieser Vorschau zeigt, prüft und testet das Layout; das Speichern kommt mit den Änderungsfunktionen des Panels, bis dahin speichert `actions.ArrangePipeline` ein Layout so, wie es die Seite tun wird.) Die im Panel gebauten Komponenten liegen vorerst im Arbeitsspeicher (`Config.Firewall.Components`, ein beliebiges `components.Repository`): Der Store, den alle Server teilen, kommt mit dem Komponenteneditor des Panels.

Eine von Hand gebaute Pipeline (`inspection.NewInspectionPipeline`, wie im Schnellstart) läuft weiterhin so, wie sie gebaut wurde (mit `shieldon.NewFirewall`, nicht `Shieldon.Firewall`): Reihenfolge und Schalter des Panels erreichen sie nicht, und die Seite „System“ weist darauf hin, wenn `panel.New` sie erhält (`panel.Firewall.Pipeline`, ohne die `PanelOptions` von `setup`, die eine solche ablehnen). Die Pipeline eines Katalogs (`Shieldon.Pipeline()`) gehört nicht dazu: Übergeben Sie dem Panel ihren Katalog (`panel.Firewall.Catalog`), wie es `Shieldon.PanelOptions` tut.

MySQL mit der Verbindung der Anwendung, der Rest in einer JSON-Datei (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Die Zähler und die Sessions des Panels in einem Redis, das alle Server teilen (ein beliebiger `contracts.Cache`: Get, Set mit TTL, Delete), die Tabellen in PostgreSQL:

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

Ganz ohne SQL-Treiber, nur über die Umgebung, mit dem Treiber `file`: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

Die Kommandozeile liest dieselbe Konfiguration (`--config <file.json>` und die Variablen): `shieldon migrate` legt die Tabellen an, `shieldon admin` verwaltet die Konten des Panels dort, wo die Konfiguration sie ablegt. Sie bindet keinen SQL-Treiber ein und öffnet daher nur die Treiber `memory` und `file`; für eine SQL-Datenbank führen Sie `setup.Command` aus einem kleinen Programm der Anwendung aus, das deren Treiber einbindet und die Verbindung übergibt:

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

Mit `Config` liest der Befehl selbst keine Umgebungsvariable: Übergeben Sie ihm das, woraus der Server baut. In einem Terminal (`os.Stdin`) wird das Passwort wie bei `shieldon admin` zweimal ohne Echo abgefragt; per Pipe übergeben, ist es die erste Zeile.

## Admin-Panel (Vorschau)

Das Paket `panel` stellt das Admin-Panel des PHP-Pakets bereit: dasselbe React-Frontend (gebaut und in das Paket einkompiliert, Sie brauchen also nie Node) und, Stufe für Stufe, dieselbe API, wie [contracts/panel](../contracts/panel/README.md) sie beschreibt. Diese Vorschau liefert die Seiten, die Anmeldung (ein Passwort, dann ein TOTP-Code oder ein Wiederherstellungscode, wenn die Zwei-Faktor-Authentifizierung aktiv ist, mit der Anmeldedrosselung aus dem Vertrag), den Sudo-Modus, die Seite „Konto“ (Passwort, Einrichtung der Zwei-Faktor-Authentifizierung und Wiederherstellungscodes) sowie, zum Lesen, die Seiten „Dashboard“, „Regeln“, „Logs“, „Audit-Log“, „Benutzer“, „Einstellungen“, „System“, „Edge-Firewalls“ (mit der Blockliste jedes Anbieters, seinem Verbindungstest und den Adressbereichen der Edge-Netze) und „Regelkomponenten“ (die Pipeline, die Reihenfolgeprüfung, ein Probelauf mit einer Beispielanfrage, die Scanner-Probes und ihr Tester). Das Ändern von Regeln, Einstellungen, Komponenten und Konten im Panel sowie die übrigen Seiten folgen in den nächsten Stufen. Die Seiten sprechen von dieser Portierung, nicht vom PHP-Paket: von ihrer Konfiguration und ihrem Code, ihren `SHIELDON_*`-Variablen und `shieldon migrate`, in allen 15 Sprachen ([PANEL.md](../PANEL.md), „The frontend's own words“); den MCP-Server und die REST-API gibt es in dieser Portierung noch nicht, und die Seiten sagen das.

Die Anmeldeseite zeigt, solange noch kein Owner existiert, weiterhin den Befehl des PHP-Pakets (`php artisan shieldon:admin create`), den das Frontend selbst schreibt; der Befehl dieser Portierung ist `shieldon admin create`, siehe unten.

Das Panel hat eigene Konten, gespeichert in einer Datei (`panel.FileAccountStore`), in der SQL-Datenbank der Anwendung (`panel.SQLAccountStore`, die Tabelle `shieldon_panel_users`) oder in einem beliebigen `panel.AccountStore`. Legen Sie den ersten Owner über die Kommandozeile an, niemals über das Web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` setzt ein neues Passwort, `reset-2fa` schaltet die Zwei-Faktor-Authentifizierung ab, `list` zeigt die Konten; die Konten liegen dort, wo die Konfiguration sie ablegt („Den Speicher wählen“), oder in der Datei von `--accounts`, die standardmäßig `$SHIELDON_PANEL_ACCOUNTS` ist.) Die Methode `Panel` dessen, was `setup.Build` zurückgibt, baut das Panel auf den konfigurierten Stores auf; von Hand:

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

Die Seiten lesen die Firewall aus `panel.Options.Firewall`: Geben Sie dort dieselben `Rules`, `Logs`, `Settings` und `EdgeState` an, die die Middleware nutzt, sowie den `Catalog` der Stufen, die die Firewall ausführt. Dann zeigt das Panel, was die Firewall tatsächlich tut, und seine Reihenfolge und Schalter gelten. Die `PanelOptions` von `setup.Build` füllen die vier Stores, den `Catalog` (`Shieldon.Catalog`, den `Shieldon.Firewall` ausführt) und das `Environment` (jedes Feld, das die Anwendung leer lässt; die eigenen `Environment.Checks` der Anwendung laufen nach denen der Konfiguration) aus der Konfiguration. `TrustedEdge` und die Adressbereiche des Edge kommen aus der Visitor-Factory (`trusted_proxies`, `Shieldon.Visitors`), `TrustedBots` aus der Stufe der vertrauenswürdigen Crawler, die der Katalog ausführt. Den Rest setzt die Anwendung, denn nur sie kennt ihn: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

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

Die Seite „System“ beschreibt die Installation in Go-Begriffen: die Go-Version und die Plattform, die `SHIELDON_*`-Umgebungsvariablen, wo jede Art von Daten liegt, und Zustandsprüfungen (die Datenbank antwortet, jeder Store lässt sich lesen, die gespeicherten Zugangsdaten lassen sich öffnen, die Reihenfolge der Pipeline, die Edge-Firewalls, ein Owner kann sich anmelden). Das Audit-Log zeichnet jede Anmeldung und jede Kontoänderung auf, im Arbeitsspeicher (die neuesten 10000 Einträge) oder in der Tabelle `shieldon_panel_audit` (`panel.SQLAuditStore`, für ein aus dem Internet erreichbares Panel); `Prune(ctx, before)` löscht die älteren Einträge.

Hinter einem Proxy oder Load Balancer geben Sie dem Panel die Visitor-Factory der Middleware (`Options.Visitors`), damit die Anmeldedrosselung und die letzte Anmeldung die Adresse des Clients sehen. Bei mehreren Servern legen Sie Konten und Sessions dort ab, wo jeder Server sie sieht, in der Datenbank der Anwendung, und teilen die Zähler (`Options.Counters`):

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

`shieldon admin` öffnet die Treiber `file` und `memory` sowie Kontodateien; für Konten in SQL führen Sie `setup.Command` (siehe oben) oder `panel.AdminCommand` über `SQLAccountStore` aus einem Programm aus, das Ihren Treiber einbindet. [PANEL.md](../PANEL.md) beschreibt, wie das Frontend aus dem PHP-Repository kopiert, gebaut und geprüft wird, was sich von PHP unterscheidet und wie die Fälle und Screenshots des Vertrags nachgespielt werden.

## Dokumentation

Die [Dokumentationsübersicht](https://terrylinooo.github.io/shieldon.go/de/guide/) beschreibt jeden Leitfaden. Die API-Referenz finden Sie auf [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Erste Schritte**: [Installation](https://terrylinooo.github.io/shieldon.go/de/guide/installation.html), [Funktionsweise](https://terrylinooo.github.io/shieldon.go/de/guide/how-it-works.html), [Konfiguration](https://terrylinooo.github.io/shieldon.go/de/guide/configuration.html), [Die Middleware](https://terrylinooo.github.io/shieldon.go/de/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/de/guide/frameworks.html).
- **Schutz**: [Regelkomponenten](https://terrylinooo.github.io/shieldon.go/de/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/de/guide/honeypot.html), [Scanner-Probes](https://terrylinooo.github.io/shieldon.go/de/guide/scanner-probes.html), [Anfragen für andere Websites sperren](https://terrylinooo.github.io/shieldon.go/de/guide/cross-site-bans.html), [Der JavaScript-Cookie](https://terrylinooo.github.io/shieldon.go/de/guide/javascript-cookie.html), [CAPTCHA-Treiber](https://terrylinooo.github.io/shieldon.go/de/guide/captcha.html).
- **Betrieb**: [Benachrichtigungen](https://terrylinooo.github.io/shieldon.go/de/guide/alerts.html), [Edge-Firewalls](https://terrylinooo.github.io/shieldon.go/de/guide/edge-firewalls.html), [Speicher](https://terrylinooo.github.io/shieldon.go/de/guide/storage.html), [Betrieb auf mehreren Servern](https://terrylinooo.github.io/shieldon.go/de/guide/several-servers.html), [Bekannte Einschränkungen](https://terrylinooo.github.io/shieldon.go/de/guide/known-limitations.html).
- **Über die Middleware hinaus**: [Erweiterung](https://terrylinooo.github.io/shieldon.go/de/guide/extending.html), [Ohne die Middleware](https://terrylinooo.github.io/shieldon.go/de/guide/without-middleware.html).
- **Die Portierung**: [PORTING.md](../PORTING.md) ordnet jeder PHP-Datei ihr Go-Gegenstück zu und führt jede beabsichtigte Abweichung von PHP auf; [PANEL.md](../PANEL.md) tut dasselbe für das Admin-Panel.

## Auch verfügbar für

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), das Original, mit Laravel-Integration und Admin-Panel ([Dokumentation](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Entwicklung

```sh
scripts/check.sh
```

führt sämtliche Prüfungen aus: gofmt, go vet, staticcheck, den Architekturtest, die Testsuite mit `-race` und eine Prüfung auf 100,0 % Anweisungsabdeckung. Alle Prüfungen müssen bestehen, bevor eine Änderung übernommen wird. Die Version der Toolchain ist in `mise.toml` festgelegt. [CHANGELOG.md](../CHANGELOG.md) listet die Änderungen pro Release auf.

## Autor

Erstellt von **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Deutsch)](https://terryl.in/de/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Lizenz

MIT
