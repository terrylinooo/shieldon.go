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

Dietro una CDN o un load balancer, passa `Options.Visitors` creato con `httpx.NewVisitorFactory` (i tuoi proxy) oppure con `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), oppure, con `setup`, il `Shieldon.Visitors` che costruisce `trusted_proxies`; altrimenti ogni visitatore avrà l'indirizzo del proxy e sarà il proxy stesso a essere bannato. Consulta [Installazione](https://terrylinooo.github.io/shieldon.go/it/guide/installation.html#behind-a-cdn-or-a-load-balancer). Pianifica la pulizia dei ban scaduti e dei contatori con un job; consulta [Archiviazione](https://terrylinooo.github.io/shieldon.go/it/guide/storage.html#scheduled-clean-up).

## Scegliere l'archiviazione

L'Avvio rapido crea ogni store con il suo costruttore e lo collega a mano, e questa resta la strada per qualsiasi caso insolito. Il package `setup`, invece, costruisce gli stessi oggetti a partire da un'unica configurazione, come fa `config/shieldon.php` nel package PHP (`database.connection`, `counters.cache_store`): dove si trovano le tabelle, dove si trovano i contatori e dove il pannello di amministrazione conserva le sue sessioni.

| Chiave | Valori | Cosa contiene |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | le regole, i log, le impostazioni e lo stato edge del firewall, e gli account e la policy di autenticazione a due fattori del pannello |
| `database.path` | una directory | i file del driver `file` |
| `database.connection` | il `*sql.DB` dell'app (solo da codice) | obbligatorio per `sqlite`, `mysql` e `pgsql`: il modulo non include alcun driver SQL, quindi è l'app ad aprire il database con il driver che importa |
| `database.prefix` | `shieldon_` per impostazione predefinita | il prefisso delle tabelle SQL |
| `counters.driver` | `database` (predefinito), `cache`, `memory` | i contatori dei filtri, del CAPTCHA e degli accessi al pannello; `cache` riceve `counters.cache`, un `contracts.Cache` (solo da codice) |
| `panel.sessions.driver` | `database` (predefinito), `cache`, `memory` | le sessioni del pannello; `cache` riceve `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | le opzioni del pannello |

`memory` tiene tutto nel processo: solo per test e demo, perché un riavvio dimentica ogni ban, log e account (con questo driver, anche i contatori e le sessioni passano per impostazione predefinita a `memory`). `file` non richiede alcun driver: gli account e la policy di autenticazione a due fattori del pannello sono file JSON nella directory, i contatori e le sessioni una cache su file al suo interno; le regole, i log, le impostazioni e lo stato edge del firewall non hanno uno store su file e restano in memoria, quindi affidali a un database SQL quando i ban devono sopravvivere a un riavvio.

Quale driver si adatta a quale deployment:

| Deployment | `database.driver` | Contatori e sessioni |
| --- | --- | --- |
| test, demo | `memory` | `memory` (il predefinito con questo driver) |
| un solo server | `file` (ban e log in memoria) o `sqlite` | `database` (il predefinito) |
| più server dietro un load balancer | `mysql` o `pgsql`, raggiungibile da ogni server | `database`, oppure `cache` su un Redis condiviso da tutti i server |

`file` e `sqlite` appartengono a un solo host: con più server, ognuno avrebbe i propri ban, log, impostazioni, contatori e sessioni (e, con `file`, i propri account). [Esecuzione su più server](https://terrylinooo.github.io/shieldon.go/it/guide/several-servers.html) spiega cos'altro va condiviso.

La configurazione arriva da JSON (`setup.LoadConfig`, chiavi in snake_case), dal codice (`setup.Config`, l'unico modo per passare una connessione o una cache) oppure dall'ambiente: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` e `SHIELDON_PANEL_SESSION_MINUTES`. Una chiave impostata dalla configurazione prevale sulla sua variabile, e la variabile sul valore predefinito (`cfg.WithEnv(os.Getenv)`): il codice dice quello che dice, il deploy dice il resto. `setup.Build` la verifica indicando la chiave errata (`database.connection is required for driver mysql: ...`) e restituisce gli store, il Firewall e il pannello costruiti sopra di essi; niente è globale. `Migrate` crea tutte le tabelle di cui hanno bisogno, comprese quelle del pannello, e può essere eseguito a ogni deploy. `database.prefix` dà il nome solo alle tabelle SQL, quindi viene rifiutato con `memory` e `file`; un `SHIELDON_DB_PREFIX` vuoto conta come non impostato, perciò l'assenza totale di prefisso si indica in JSON (`"prefix": ""`) o nel codice. `panel.session_minutes` a 0 (o non impostato) corrisponde al valore predefinito, 30.

Un file SQLite, aperto con il driver dell'app:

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

### Le fasi eseguite dal firewall

`Shieldon.Firewall()` esegue le fasi di `Config.Firewall.Stages` (solo da codice), così come il package PHP esegue `shieldon.stages`: nel loro ordine e attive, con tutte le altre fasi integrate proposte disattivate e i componenti creati nel pannello anch'essi disattivati, e con l'ordine e gli interruttori salvati dalla pagina Componenti delle regole del pannello applicati sopra. Niente viene costruito in anticipo:

- `pipeline.Builtin(pipeline.IDIP)` e gli altri id integrati vengono costruiti da Shieldon a partire dalle impostazioni in vigore (`rules.ip.deny`, `filters.frequency.per_minute`, ...) e dagli store configurati, quindi una fase integrata attivata nel pannello funziona senza alcun codice dell'app. Fasi `nil` equivalgono a `pipeline.DefaultStages()`, quelle del package PHP: la regola IP, le regole salvate, i crawler attendibili, l'honeypot, le sonde degli scanner, le regole su user agent e header e il filtro di frequenza.
- `pipeline.Instance(stage)` è una fase costruita dall'app; `pipeline.Lazy((*GeoRule)(nil), factory)` è una fase che `factory` costruisce solo finché è attiva, descritta nel frattempo dal suo tipo. `Overrides` (per id) costruisce una fase integrata alla maniera dell'app.
- `Traps` (il file delle trappole dell'honeypot), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (le query DNS al minuto dei crawler attendibili e per quanto tempo un esito viene ricordato), `HeaderDeny` e `Resolver` sono ciò che serve alle fasi integrate oltre alle impostazioni.

Il firewall legge il layout e le impostazioni salvate a ogni richiesta (una lettura della tabella delle impostazioni; le impostazioni non vengono messe in cache) e ricostruisce le fasi attive solo quando è cambiata un'impostazione o un componente attivo: un interruttore modificato nel pannello è in vigore dalla richiesta successiva, in ogni processo che condivide il database, senza riavvio, e una fase disattivata non viene mai costruita. Ogni richiesta costa quella lettura, una lettura dei componenti attivi (se ce ne sono) e uno SHA-256 delle impostazioni come marcatore di versione; una richiesta che trova le fasi in vigore non acquisisce alcun lock, e le richieste che incontrano una nuova versione attendono la sua unica costruzione (una factory lenta dell'app le trattiene finché è in esecuzione). Il dry run della pagina Componenti delle regole costruisce le fasi che prova come fa il firewall, quindi chiama una factory di `pipeline.Lazy` a ogni prova: una factory non deve avere effetti sul mondo esterno.

Il pannello e il firewall condividono i loro store: i `Rules`, `Logs`, `Settings` ed `EdgeState` di `Config.Panel.Firewall`, se forniti, sostituiscono ovunque quelli configurati (i campi di `Shieldon`, il catalogo, il firewall), e `setup.Build` rifiuta un `Panel.Firewall.Catalog` o un `Panel.Firewall.Pipeline` (passa le fasi proprie dell'app in `Config.Firewall.Stages`, con `pipeline.Instance` per una già costruita). Allo stesso modo, `panel.New` legge le impostazioni tramite il loader del suo `Firewall.Catalog` e rifiuta un `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` o `Firewall.Schema` diverso da quello del catalogo. (In questa anteprima, la pagina Componenti delle regole mostra, verifica e prova il layout; il salvataggio arriverà con le modifiche dal pannello e, fino ad allora, `actions.ArrangePipeline` salva un layout come farà la pagina.) Per ora i componenti creati nel pannello restano in memoria (`Config.Firewall.Components`, qualsiasi `components.Repository`): lo store condiviso da tutti i server arriverà con l'editor dei componenti del pannello.

Una pipeline costruita a mano (`inspection.NewInspectionPipeline`, l'Avvio rapido) continua a funzionare così come è stata costruita (con `shieldon.NewFirewall`, non con `Shieldon.Firewall`): l'ordine e gli interruttori del pannello non la raggiungono, e la pagina Sistema lo segnala quando viene passata a `panel.New` (`panel.Firewall.Pipeline`, senza le `PanelOptions` di `setup`, che la rifiutano). La pipeline di un catalogo (`Shieldon.Pipeline()`) non rientra in questo caso: passa al pannello il suo catalogo (`panel.Firewall.Catalog`), come fa `Shieldon.PanelOptions`.

MySQL con la connessione dell'app, il resto in un file JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

I contatori e le sessioni del pannello in un Redis condiviso da tutti i server (qualsiasi `contracts.Cache`: Get, Set con un TTL, Delete), le tabelle in PostgreSQL:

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

Senza alcun driver SQL, il driver `file` configurato solo dall'ambiente: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

La riga di comando legge la stessa configurazione (`--config <file.json>` e le variabili): `shieldon migrate` crea le tabelle, `shieldon admin` gestisce gli account del pannello là dove la configurazione li conserva. Non include alcun driver SQL, quindi apre solo i driver `memory` e `file`; per un database SQL, esegui `setup.Command` da un piccolo programma dell'app, che include il suo driver e fornisce la connessione:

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

Con `Config`, il comando non legge da sé alcuna variabile d'ambiente: passagli ciò da cui si costruisce il server. Su un terminale (`os.Stdin`), la password viene chiesta due volte senza eco, come con `shieldon admin`; se arriva da una pipe, è la prima riga.

## Pannello di amministrazione (anteprima)

Il package `panel` serve il pannello di amministrazione del package PHP: lo stesso frontend React (compilato e incluso nel package, quindi non ti serve mai Node) e, fase dopo fase, la stessa API, come la descrive [contracts/panel](../contracts/panel/README.md). Questa anteprima serve le pagine, l'accesso (una password, poi un codice TOTP o un codice di recupero quando l'autenticazione a due fattori è attiva, con il limite ai tentativi di accesso previsto dal contratto), la modalità sudo, la pagina Account (la password, la configurazione dell'autenticazione a due fattori e i codici di recupero) e, in sola lettura, le pagine Dashboard, Regole, Log, Registro di audit, Utenti, Impostazioni, Sistema, Firewall edge (con la blocklist di ogni provider, il suo test di connessione e gli intervalli di indirizzi delle reti edge) e Componenti delle regole (la pipeline, il controllo dell'ordine, un dry run su una richiesta di esempio, le sonde degli scanner e il loro tester). La modifica di regole, impostazioni, componenti e account dal pannello, e le altre pagine, arriveranno nelle prossime fasi. Le pagine parlano di questo port, non del package PHP: la sua configurazione e il suo codice, le sue variabili `SHIELDON_*` e `shieldon migrate`, in tutte le 15 lingue ([PANEL.md](../PANEL.md), "The frontend's own words"); il server MCP e la REST API non fanno ancora parte di questo port, e le pagine lo segnalano.

La pagina di accesso, finché non esiste il primo Owner, mostra ancora il comando del package PHP (`php artisan shieldon:admin create`), che il frontend scrive da sé; quello di questo port è `shieldon admin create`, qui sotto.

Il pannello ha account propri, conservati in un file (`panel.FileAccountStore`), nel database SQL dell'app (`panel.SQLAccountStore`, la tabella `shieldon_panel_users`) o in qualsiasi `panel.AccountStore`. Crea il primo Owner dalla riga di comando, mai dal web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` imposta una nuova password, `reset-2fa` disattiva l'autenticazione a due fattori, `list` mostra gli account; gli account si trovano dove la configurazione li conserva ("Scegliere l'archiviazione") oppure nel file di `--accounts`, che per impostazione predefinita è `$SHIELDON_PANEL_ACCOUNTS`.) Il metodo `Panel` di ciò che restituisce `setup.Build` costruisce il pannello sugli store configurati; a mano:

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

Le pagine leggono il firewall da `panel.Options.Firewall`: passagli gli stessi `Rules`, `Logs`, `Settings` ed `EdgeState` che usa il middleware, e il `Catalog` delle fasi eseguite dal firewall, così il pannello mostra ciò che fa il firewall e il suo ordine e i suoi interruttori sono in vigore. Le `PanelOptions` di `setup.Build` compilano a partire dalla configurazione i quattro store, il `Catalog` (`Shieldon.Catalog`, quello che esegue `Shieldon.Firewall`) e l'`Environment` (ogni campo che l'app lascia vuoto; gli `Environment.Checks` propri dell'app vengono eseguiti dopo quelli della configurazione). `TrustedEdge` e gli intervalli di indirizzi dell'edge provengono dalla factory dei visitatori (`trusted_proxies`, `Shieldon.Visitors`), e `TrustedBots` dalla fase dei crawler attendibili eseguita dal catalogo. Il resto spetta all'app, perché solo lei li conosce: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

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

La pagina Sistema descrive l'installazione nei termini di Go: la versione di Go e la piattaforma, le variabili d'ambiente `SHIELDON_*`, dove viene conservato ogni tipo di dato e i controlli di salute (il database risponde, ogni store è leggibile, le credenziali salvate si aprono, l'ordine della pipeline, i firewall edge, un Owner può accedere). Il registro di audit registra ogni accesso e ogni modifica degli account, in memoria (le 10000 voci più recenti) o nella tabella `shieldon_panel_audit` (`panel.SQLAuditStore`, per un pannello raggiungibile da Internet); `Prune(ctx, before)` elimina le voci più vecchie.

Dietro un proxy o un load balancer, passa al pannello la factory dei visitatori del middleware (`Options.Visitors`), così il limite ai tentativi di accesso e l'ultimo accesso vedono l'indirizzo del client. Con più server, conserva gli account e le sessioni dove ogni server li vede, nel database dell'app, e condividi i contatori (`Options.Counters`):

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

`shieldon admin` apre i driver `file` e `memory` e i file degli account; per gli account in SQL, esegui `setup.Command` (vedi sopra) o `panel.AdminCommand` su `SQLAccountStore` da un programma che includa il tuo driver. [PANEL.md](../PANEL.md) spiega come il frontend viene copiato dal repository PHP, compilato e verificato, cosa differisce da PHP e come vengono rieseguiti i casi e gli screenshot del contratto.

## Documentazione

L'[indice della documentazione](https://terrylinooo.github.io/shieldon.go/it/guide/) descrive ciascuna guida. Il riferimento dell'API si trova su [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Per iniziare**: [Installazione](https://terrylinooo.github.io/shieldon.go/it/guide/installation.html), [Come funziona](https://terrylinooo.github.io/shieldon.go/it/guide/how-it-works.html), [Configurazione](https://terrylinooo.github.io/shieldon.go/it/guide/configuration.html), [Il middleware](https://terrylinooo.github.io/shieldon.go/it/guide/middleware.html), [Framework](https://terrylinooo.github.io/shieldon.go/it/guide/frameworks.html).
- **Protezione**: [Componenti delle regole](https://terrylinooo.github.io/shieldon.go/it/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/it/guide/honeypot.html), [Sonde degli scanner](https://terrylinooo.github.io/shieldon.go/it/guide/scanner-probes.html), [Bannare le richieste effettuate per altri siti](https://terrylinooo.github.io/shieldon.go/it/guide/cross-site-bans.html), [Il cookie JavaScript](https://terrylinooo.github.io/shieldon.go/it/guide/javascript-cookie.html), [Driver CAPTCHA](https://terrylinooo.github.io/shieldon.go/it/guide/captcha.html).
- **Operatività**: [Avvisi](https://terrylinooo.github.io/shieldon.go/it/guide/alerts.html), [Firewall edge](https://terrylinooo.github.io/shieldon.go/it/guide/edge-firewalls.html), [Archiviazione](https://terrylinooo.github.io/shieldon.go/it/guide/storage.html), [Esecuzione su più server](https://terrylinooo.github.io/shieldon.go/it/guide/several-servers.html), [Limitazioni note](https://terrylinooo.github.io/shieldon.go/it/guide/known-limitations.html).
- **Oltre il middleware**: [Estensione](https://terrylinooo.github.io/shieldon.go/it/guide/extending.html), [Senza il middleware](https://terrylinooo.github.io/shieldon.go/it/guide/without-middleware.html).
- **Il port**: [PORTING.md](../PORTING.md) associa ogni file PHP al suo corrispettivo in Go ed elenca ogni differenza intenzionale rispetto a PHP; [PANEL.md](../PANEL.md) fa lo stesso per il pannello di amministrazione.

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
