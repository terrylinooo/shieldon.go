# Installation {#installation}

[Gesamte Dokumentation](README.md)

Diese Seite beschreibt die Installation von Shieldon in einer Go-Anwendung: die Voraussetzungen, das Modul, seine Tabellen, die Middleware um Ihren Router, die Adresse des Clients hinter einem CDN oder Load Balancer, die geplante Bereinigung, eine kurze Funktionsprüfung und die Schritte nach einem Update.

## Voraussetzungen {#requirements}

- Go 1.24 oder neuer.
- Kein Modul von Drittanbietern: Shieldon hängt ausschließlich von der Standardbibliothek ab.
- Eine Datenbank für die Regeln (Sperren und Freigaben), die Zähler und die Protokolle: MySQL (oder MariaDB), PostgreSQL oder SQLite, angebunden über `database/sql` und einen Treiber, den Sie selbst importieren, etwa `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` oder `github.com/jackc/pgx/v5/stdlib`. Ein einzelner Prozess kann stattdessen alles im Arbeitsspeicher halten ([Speicher](storage.md#in-memory)).
- Bei mehreren Servern Stores, die sich alle Server teilen; siehe [Betrieb auf mehreren Servern](several-servers.md).

## Das Modul installieren {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

Der Importpfad lautet `github.com/terrylinooo/shieldon.go`; das Root-Paket heißt `shieldon`. Die API-Referenz finden Sie auf [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Die Tabellen anlegen {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` legt die Tabellen mit dem Tabellenpräfix an, das Sie `sqlstore.NewDatabase` übergeben. Führen Sie dies bei der Installation aus und nach jedem Update erneut: Es ergänzt, was fehlt, und lässt alles Übrige unverändert. Es handelt sich um die Tabellen des PHP-Projekts mit denselben Namen und Spalten, sodass sich ein PHP- und ein Go-Dienst diese teilen können. `Schema.Statements()` liefert das SQL für ein eigenes Migrationswerkzeug.

## Routen schützen {#protect-your-routes}

Erstellen Sie die Stores, die Stufen und die Firewall einmalig beim Start und umschließen Sie Ihren gesamten Router mit der Middleware:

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

- Die Pipeline führt die Stufen in der Reihenfolge aus, in der Sie sie übergeben: zuerst die Regeln, dann die Filter. [Funktionsweise](how-it-works.md#the-inspection-pipeline) listet jede Stufe in der Reihenfolge auf, in der das PHP-Projekt sie ausliefert, und [Konfiguration](configuration.md) die Optionen jeder einzelnen.
- `127.0.0.1` steht hier auf der IP-Zulassungsliste, sodass Anfragen, die Sie von der Maschine selbst senden, nie weiter geprüft werden. Lassen Sie den Eintrag weg, um die Limits lokal auszuprobieren.
- Umschließen Sie den gesamten Router, nicht einzelne Routen: Die [Scanner-Probes](scanner-probes.md) und der [Honeypot](honeypot.md) fangen Anfragen an Pfade ab, die keine Route bedient. [Frameworks](frameworks.md) zeigt Chi, Gorilla, Echo, Gin und Fiber.
- Die Firewall arbeitet nach dem Prinzip Fail Closed (im Zweifel blockieren): Ist ein Store nicht erreichbar, erhält der Besucher eine 503 ([Die Middleware](middleware.md#when-the-firewall-cannot-decide)).

## Hinter einem CDN oder Load Balancer {#behind-a-cdn-or-a-load-balancer}

Standardmäßig ist der Client `r.RemoteAddr`. Hinter einem Proxy kommt jede Anfrage vom Proxy, also trifft jede Sperre ihn – und damit alle. Bevor Sie hinter einem solchen live gehen, übergeben Sie `Options.Visitors`, erstellt mit `httpx.NewVisitorFactory` (eigene Proxys) oder `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[Die Middleware](middleware.md#behind-a-cdn-or-a-load-balancer) listet jeden Edge-Anbieter und den Header auf, den sie jeweils ausliest.

## Die Bereinigung planen {#schedule-the-clean-up}

Abgelaufene Sperren, alte Protokolle und abgelaufene Zähler werden nie während einer Anfrage entfernt. Führen Sie die Bereinigung als geplanten Job auf einem einzigen Server aus, zum Beispiel täglich:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` ist `sqlstore.NewLogRepository(db)`; siehe [Speicher](storage.md#scheduled-clean-up).

## Die Einrichtung prüfen {#check-the-setup}

Starten Sie das Programm ohne `127.0.0.1` auf der Zulassungsliste und mit einem Secret in `SHIELDON_CAPTCHA_SECRET`, und senden Sie dann sechs Anfragen innerhalb einer Sekunde:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Die ersten fünf werden mit `200` beantwortet; die sechste erhält `403` und die CAPTCHA-Seite, ebenso jede weitere Anfrage in der folgenden Stunde, bis das CAPTCHA in einem Browser gelöst wird. Die Adresse steht als temporäre Sperre in der Regeltabelle.

## Nach einem Update von Shieldon {#after-updating-shieldon}

Lesen Sie [CHANGELOG.md](../../../CHANGELOG.md) zur jeweiligen Version und führen Sie anschließend `sqlstore.NewSchema(db).Create(ctx)` erneut aus (es ergänzt, was die neue Version benötigt). Alle Server müssen dieselbe Version ausführen, da sie sich die Tabellen und die Zähler teilen.

## Siehe auch {#see-also}

- [Funktionsweise](how-it-works.md): die Stufen, die Entscheidungen und die Sperren.
- [Die Middleware](middleware.md): ihre Optionen, Sessions und Seiten.
- [Konfiguration](configuration.md): die Optionen jeder Stufe und die Laufzeiteinstellungen.
