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
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <strong>Italiano</strong> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Un firewall per applicazioni web (WAF) per Go: un middleware `net/http` senza dipendenze esterne alla libreria standard.

Shieldon esamina ogni richiesta prima del tuo handler. Rifiuta gli indirizzi e i crawler che non vuoi, verifica i motori di ricerca tramite DNS, conta con quale rapidità e in che modo insolito naviga ciascun client e mostra un CAPTCHA a quelli che sembrano script. Il visitatore che lo risolve continua a navigare; uno script che insiste può essere bannato definitivamente, e i ban permanenti possono essere inviati al tuo firewall edge.

Questo modulo è il port in Go del Core di [Shieldon](https://github.com/terrylinooo/shieldon) 3.x, la parte del progetto PHP indipendente dal framework. Usa le stesse regole di rilevamento, gli stessi valori predefiniti e le stesse soglie, oltre alle stesse tabelle del database, così un servizio PHP e uno Go possono condividerle. Il middleware funziona così com'è con `net/http`, Chi e Gorilla, e con Gin, Echo e Fiber tramite i rispettivi adapter.

## Come difende

![Livelli di Shieldon: le richieste attraversano la blocklist edge (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), che scarta i client bannati, poi il middleware del firewall e la pipeline di ispezione della tua app Go, che restituiscono allow, deny 403, challenge CAPTCHA o queue 503; i ban con scadenza restano nell'app, mentre i ban permanenti (per escalation, disattivati di default) e i ban manuali vengono inviati all'edge.](../docs/images/layers.svg)

Nella tua app ogni richiesta attraversa una pipeline di fasi. Le regole decidono in base all'aspetto della richiesta, i filtri in base al comportamento del client. Un client sospetto riceve un CAPTCHA e un ban temporaneo; uno che insiste può essere bannato definitivamente, e i ban permanenti vengono inviati al tuo firewall edge, così il client viene scartato prima di raggiungere i tuoi server. Consulta [Come funziona](https://terrylinooo.github.io/shieldon.go/it/guide/how-it-works.html).

## Funzionalità

- **[Regole](https://terrylinooo.github.io/shieldon.go/it/guide/how-it-works.html#rules)**: liste di autorizzazione e di rifiuto IP, ban salvati, user agent, header e DNS inverso.
- **[Crawler attendibili](https://terrylinooo.github.io/shieldon.go/it/guide/how-it-works.html#rules)**: Google, Bing e altri, verificati tramite DNS; gli impostori vengono rifiutati.
- **[Filtri comportamentali](https://terrylinooo.github.io/shieldon.go/it/guide/how-it-works.html#filters)**: frequenza delle richieste, un cookie JavaScript, il referer, le sessioni per client e i visitatori online.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/it/guide/captcha.html)**: un'immagine, una proof of work o un puzzle a scorrimento senza servizi di terze parti, oppure reCAPTCHA e Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/it/guide/honeypot.html)**: URL esca nascosti nel tuo JavaScript bannano gli scanner che li richiedono.
- **[Sonde degli scanner](https://terrylinooo.github.io/shieldon.go/it/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` e gli altri percorsi provati dagli scanner vengono rifiutati, e lo scanner che continua a provarci viene bannato.
- **[Componenti delle regole](https://terrylinooo.github.io/shieldon.go/it/guide/rule-components.html)**: riordina le fasi e attivale o disattivale a runtime, con un controllo dell'ordine, e crea regole senza scrivere codice.
- **[Firewall edge](https://terrylinooo.github.io/shieldon.go/it/guide/edge-firewalls.html)**: ban permanenti inviati a Cloudflare, AWS WAF, Google Cloud Armor o Azure WAF, senza alcun SDK cloud.
- **[Avvisi](https://terrylinooo.github.io/shieldon.go/it/guide/alerts.html)**: Slack, Discord e Telegram, con protezione dai flood, inviati dopo la risposta.
- **[Impostazioni di runtime e azioni](https://terrylinooo.github.io/shieldon.go/it/guide/configuration.html)**: banna, consenti e sblocca indirizzi, modifica i limiti e riordina le fasi mentre il sito è in funzione.
- **[Archiviazione](https://terrylinooo.github.io/shieldon.go/it/guide/storage.html)**: MySQL, PostgreSQL o SQLite tramite `database/sql`, qualsiasi cache per i contatori, oppure la memoria per un singolo processo; [più server](https://terrylinooo.github.io/shieldon.go/it/guide/several-servers.html) possono condividerli.
- **[Framework](https://terrylinooo.github.io/shieldon.go/it/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin e Fiber.

## Requisiti

- Go 1.24 o successivo.
- Nessun modulo di terze parti. Gli store SQL richiedono un driver `database/sql` che importi tu (ad esempio `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` o `github.com/jackc/pgx/v5/stdlib`).

La pagina [Installazione](https://terrylinooo.github.io/shieldon.go/it/guide/installation.html#requirements) riporta i dettagli.

## Avvio rapido

Installa il modulo:

```sh
go get github.com/terrylinooo/shieldon.go
```

Crea le fasi e il firewall una sola volta, all'avvio, e avvolgi l'intero router con il middleware:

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

Dietro una CDN o un load balancer, passa `Options.Visitors` creato con `httpx.NewVisitorFactory` (i tuoi proxy) oppure con `httpx.ForEdge` (Cloudflare, AWS, Google, Azure); altrimenti ogni visitatore avrà l'indirizzo del proxy e sarà il proxy stesso a essere bannato. Consulta [Installazione](https://terrylinooo.github.io/shieldon.go/it/guide/installation.html#behind-a-cdn-or-a-load-balancer). Pianifica la pulizia dei ban scaduti e dei contatori con un job; consulta [Archiviazione](https://terrylinooo.github.io/shieldon.go/it/guide/storage.html#scheduled-clean-up).

## Documentazione

L'[indice della documentazione](https://terrylinooo.github.io/shieldon.go/it/guide/) descrive ciascuna guida. Il riferimento dell'API si trova su [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Per iniziare**: [Installazione](https://terrylinooo.github.io/shieldon.go/it/guide/installation.html), [Come funziona](https://terrylinooo.github.io/shieldon.go/it/guide/how-it-works.html), [Configurazione](https://terrylinooo.github.io/shieldon.go/it/guide/configuration.html), [Il middleware](https://terrylinooo.github.io/shieldon.go/it/guide/middleware.html), [Framework](https://terrylinooo.github.io/shieldon.go/it/guide/frameworks.html).
- **Protezione**: [Componenti delle regole](https://terrylinooo.github.io/shieldon.go/it/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/it/guide/honeypot.html), [Sonde degli scanner](https://terrylinooo.github.io/shieldon.go/it/guide/scanner-probes.html), [Bannare le richieste effettuate per altri siti](https://terrylinooo.github.io/shieldon.go/it/guide/cross-site-bans.html), [Il cookie JavaScript](https://terrylinooo.github.io/shieldon.go/it/guide/javascript-cookie.html), [Driver CAPTCHA](https://terrylinooo.github.io/shieldon.go/it/guide/captcha.html).
- **Operatività**: [Avvisi](https://terrylinooo.github.io/shieldon.go/it/guide/alerts.html), [Firewall edge](https://terrylinooo.github.io/shieldon.go/it/guide/edge-firewalls.html), [Archiviazione](https://terrylinooo.github.io/shieldon.go/it/guide/storage.html), [Esecuzione su più server](https://terrylinooo.github.io/shieldon.go/it/guide/several-servers.html), [Limitazioni note](https://terrylinooo.github.io/shieldon.go/it/guide/known-limitations.html).
- **Oltre il middleware**: [Estensione](https://terrylinooo.github.io/shieldon.go/it/guide/extending.html), [Senza il middleware](https://terrylinooo.github.io/shieldon.go/it/guide/without-middleware.html).
- **Il port**: [PORTING.md](../PORTING.md) associa ogni file PHP al suo corrispettivo in Go ed elenca ogni differenza intenzionale rispetto a PHP.

## Disponibile anche per

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), l'originale, con un'integrazione per Laravel e un pannello di amministrazione ([documentazione](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Sviluppo

```sh
scripts/check.sh
```

esegue tutti i controlli: gofmt, go vet, staticcheck, il test dell'architettura, la suite di test con `-race` e una verifica della copertura delle istruzioni al 100,0%. Deve passare prima che qualsiasi modifica venga integrata. La versione della toolchain è fissata in `mise.toml`. [CHANGELOG.md](../CHANGELOG.md) elenca le modifiche di ogni release.

## Autore

Creato da **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Italiano)](https://terryl.in/it/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Licenza

MIT
