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

Hinter einem CDN oder Load Balancer übergeben Sie `Options.Visitors`, erstellt mit `httpx.NewVisitorFactory` (für Ihre eigenen Proxys) oder `httpx.ForEdge` (für Cloudflare, AWS, Google oder Azure). Andernfalls erscheint jeder Besucher mit der Adresse des Proxys, und der Proxy selbst wird gesperrt. Siehe [Installation](https://terrylinooo.github.io/shieldon.go/de/guide/installation.html#behind-a-cdn-or-a-load-balancer). Planen Sie die Bereinigung abgelaufener Sperren und Zähler als regelmäßigen Job ein. Siehe [Speicher](https://terrylinooo.github.io/shieldon.go/de/guide/storage.html#scheduled-clean-up).

## Dokumentation

Die [Dokumentationsübersicht](https://terrylinooo.github.io/shieldon.go/de/guide/) beschreibt jeden Leitfaden. Die API-Referenz finden Sie auf [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Erste Schritte**: [Installation](https://terrylinooo.github.io/shieldon.go/de/guide/installation.html), [Funktionsweise](https://terrylinooo.github.io/shieldon.go/de/guide/how-it-works.html), [Konfiguration](https://terrylinooo.github.io/shieldon.go/de/guide/configuration.html), [Die Middleware](https://terrylinooo.github.io/shieldon.go/de/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/de/guide/frameworks.html).
- **Schutz**: [Regelkomponenten](https://terrylinooo.github.io/shieldon.go/de/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/de/guide/honeypot.html), [Scanner-Probes](https://terrylinooo.github.io/shieldon.go/de/guide/scanner-probes.html), [Anfragen für andere Websites sperren](https://terrylinooo.github.io/shieldon.go/de/guide/cross-site-bans.html), [Der JavaScript-Cookie](https://terrylinooo.github.io/shieldon.go/de/guide/javascript-cookie.html), [CAPTCHA-Treiber](https://terrylinooo.github.io/shieldon.go/de/guide/captcha.html).
- **Betrieb**: [Benachrichtigungen](https://terrylinooo.github.io/shieldon.go/de/guide/alerts.html), [Edge-Firewalls](https://terrylinooo.github.io/shieldon.go/de/guide/edge-firewalls.html), [Speicher](https://terrylinooo.github.io/shieldon.go/de/guide/storage.html), [Betrieb auf mehreren Servern](https://terrylinooo.github.io/shieldon.go/de/guide/several-servers.html), [Bekannte Einschränkungen](https://terrylinooo.github.io/shieldon.go/de/guide/known-limitations.html).
- **Über die Middleware hinaus**: [Erweiterung](https://terrylinooo.github.io/shieldon.go/de/guide/extending.html), [Ohne die Middleware](https://terrylinooo.github.io/shieldon.go/de/guide/without-middleware.html).
- **Die Portierung**: [PORTING.md](../PORTING.md) ordnet jeder PHP-Datei ihr Go-Gegenstück zu und führt jede beabsichtigte Abweichung von PHP auf.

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
