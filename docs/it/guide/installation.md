# Installazione {#installation}

[Tutta la documentazione](README.md)

Questa pagina spiega come installare Shieldon in un'applicazione Go: i requisiti, il modulo, le sue tabelle, il middleware attorno al router, l'indirizzo del client dietro una CDN o un load balancer, la pulizia pianificata, una rapida verifica del funzionamento e cosa fare dopo un aggiornamento.

## Requisiti {#requirements}

- Go 1.24 o successivo.
- Nessun modulo di terze parti: Shieldon dipende soltanto dalla libreria standard.
- Un database per le regole (ban e autorizzazioni), i contatori e i log: MySQL (o MariaDB), PostgreSQL o SQLite, tramite `database/sql` e un driver che importi tu stesso, ad esempio `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` o `github.com/jackc/pgx/v5/stdlib`. Un singolo processo può invece mantenere tutto in memoria ([Archiviazione](storage.md#in-memory)).
- Su più server, store condivisi da tutti i server; consulta [Esecuzione su più server](several-servers.md).

## Installare il modulo {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

Il percorso di importazione è `github.com/terrylinooo/shieldon.go`; il suo package radice si chiama `shieldon`. Il riferimento delle API si trova su [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Creare le tabelle {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` crea le tabelle, con il prefisso delle tabelle che passi a `sqlstore.NewDatabase`. Eseguilo durante l'installazione e di nuovo dopo ogni aggiornamento: aggiunge ciò che manca e lascia invariato il resto. Le tabelle sono quelle del progetto PHP, con gli stessi nomi e le stesse colonne, quindi un servizio PHP e uno Go possono condividerle. `Schema.Statements()` restituisce l'SQL, da usare con un tuo strumento di migrazione.

## Proteggere le route {#protect-your-routes}

Crea gli store, le fasi e il firewall una sola volta, all'avvio, e avvolgi l'intero router con il middleware:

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

- La pipeline esegue le fasi nell'ordine in cui le fornisci: prima le regole, poi i filtri. [Come funziona](how-it-works.md#the-inspection-pipeline) elenca ogni fase nell'ordine in cui le fornisce il progetto PHP e [Configurazione](configuration.md) le opzioni di ciascuna.
- Qui `127.0.0.1` è nella lista di autorizzazione IP, quindi le richieste inviate dalla macchina stessa non vengono mai ispezionate oltre. Toglilo per provare i limiti in locale.
- Avvolgi l'intero router, non le singole route: le [sonde degli scanner](scanner-probes.md) e l'[honeypot](honeypot.md) intercettano le richieste verso percorsi che nessuna route gestisce. [Framework](frameworks.md) mostra Chi, Gorilla, Echo, Gin e Fiber.
- Il firewall è fail-closed: quando uno store non è disponibile, il visitatore riceve un 503 ([Il middleware](middleware.md#when-the-firewall-cannot-decide)).

## Dietro una CDN o un load balancer {#behind-a-cdn-or-a-load-balancer}

Per impostazione predefinita il client è `r.RemoteAddr`. Dietro un proxy ogni richiesta proviene dal proxy, quindi ogni ban ricade su di esso, e su tutti. Prima di andare in produzione dietro un proxy, passa `Options.Visitors` creato con `httpx.NewVisitorFactory` (i tuoi proxy) o `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[Il middleware](middleware.md#behind-a-cdn-or-a-load-balancer) elenca ogni edge e l'header che legge.

## Pianificare la pulizia {#schedule-the-clean-up}

I ban scaduti, i log vecchi e i contatori scaduti non vengono mai rimossi durante le richieste. Esegui la pulizia da un job pianificato, su un solo server, ad esempio ogni giorno:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` è `sqlstore.NewLogRepository(db)`; consulta [Archiviazione](storage.md#scheduled-clean-up).

## Verificare la configurazione {#check-the-setup}

Avvia il programma senza `127.0.0.1` nella lista di autorizzazione e con un segreto in `SHIELDON_CAPTCHA_SECRET`, poi invia sei richieste entro un secondo:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Le prime cinque rispondono `200`; la sesta riceve `403` e la pagina del CAPTCHA, così come ogni richiesta nell'ora successiva, finché il CAPTCHA non viene risolto in un browser. L'indirizzo compare nella tabella delle regole come ban temporaneo.

## Dopo l'aggiornamento di Shieldon {#after-updating-shieldon}

Leggi [CHANGELOG.md](../../../CHANGELOG.md) per la release, poi esegui di nuovo `sqlstore.NewSchema(db).Create(ctx)` (aggiunge ciò che serve alla nuova release). Tutti i server devono eseguire la stessa versione: condividono le tabelle e i contatori.

## Vedi anche {#see-also}

- [Come funziona](how-it-works.md): le fasi, i verdetti e i ban.
- [Il middleware](middleware.md): le sue opzioni, le sessioni e le pagine.
- [Configurazione](configuration.md): le opzioni di ciascuna fase e le impostazioni di runtime.
