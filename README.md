<h1><img src="docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <strong>English</strong> ·
  <a href="readmes/README.zh-tw.md">繁體中文</a> ·
  <a href="readmes/README.zh-cn.md">简体中文</a> ·
  <a href="readmes/README.ja.md">日本語</a> ·
  <a href="readmes/README.ko.md">한국어</a> ·
  <a href="readmes/README.fr.md">Français</a> ·
  <a href="readmes/README.de.md">Deutsch</a> ·
  <a href="readmes/README.es.md">Español</a> ·
  <a href="readmes/README.pt.md">Português</a> ·
  <a href="readmes/README.it.md">Italiano</a> ·
  <a href="readmes/README.ru.md">Русский</a> ·
  <a href="readmes/README.tr.md">Türkçe</a> ·
  <a href="readmes/README.vi.md">Tiếng Việt</a> ·
  <a href="readmes/README.id.md">Bahasa Indonesia</a> ·
  <a href="readmes/README.ar.md">العربية</a>
</p>

A web application firewall for Go: `net/http` middleware with no
dependencies outside the standard library.

Shieldon looks at every request before your handler does. It denies
addresses and crawlers you do not want, verifies search engines by DNS,
counts how fast and how strangely each client browses, and shows a CAPTCHA
to the ones that look like scripts. A visitor who solves it goes on
browsing; a script that keeps hammering can be banned for good, and the
permanent bans can be pushed to your edge firewall.

This module is the Go port of [Shieldon](https://github.com/terrylinooo/shieldon)
3.x Core, the framework-agnostic part of the PHP project: the same
detection rules, defaults and thresholds, and the same database tables,
so a PHP and a Go service can share them. The middleware works with
`net/http`, Chi and Gorilla as it is, and with Gin, Echo and Fiber
through their adapters.

## How it defends

![Shieldon's layers: requests pass the edge blocklist (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) which drops banned clients, then your Go app's firewall middleware and inspection pipeline returning allow, deny 403, challenge CAPTCHA or queue 503; bans that expire stay in the app while permanent bans (by escalation, off by default) and manual bans are pushed to the edge.](docs/images/layers.svg)

Every request runs through a pipeline of stages in your app. Rules decide
from what the request looks like, filters from how the client behaves. A
suspicious client gets a CAPTCHA and a temporary ban; one that keeps going
can be banned for good, and permanent bans are pushed out to your edge
firewall, so the client is dropped before it reaches your servers. See
[How it works](https://terrylinooo.github.io/shieldon.go/guide/how-it-works.html).

## Features

- **[Rules](https://terrylinooo.github.io/shieldon.go/guide/how-it-works.html#rules)**: IP allow and deny
  lists, stored bans, user agents, headers and reverse DNS.
- **[Trusted crawlers](https://terrylinooo.github.io/shieldon.go/guide/how-it-works.html#rules)**: Google,
  Bing and others verified by DNS; impostors are denied.
- **[Behaviour filters](https://terrylinooo.github.io/shieldon.go/guide/how-it-works.html#filters)**:
  request rates, a JavaScript cookie, the referer, sessions per client and
  visitors online.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/guide/captcha.html)**: an image, proof of work or a
  slider puzzle with no third party, or reCAPTCHA and Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/guide/honeypot.html)**: decoy URLs hidden in your
  JavaScript ban the scanners that request them.
- **[Scanner probes](https://terrylinooo.github.io/shieldon.go/guide/scanner-probes.html)**: `/.env`,
  `/wp-login.php` and the other paths scanners try are denied, and a
  scanner that keeps trying is banned.
- **[Rule components](https://terrylinooo.github.io/shieldon.go/guide/rule-components.html)**: reorder and
  switch the stages at run time, with an order check, and build rules
  without code.
- **[Edge firewalls](https://terrylinooo.github.io/shieldon.go/guide/edge-firewalls.html)**: permanent bans
  pushed to Cloudflare, AWS WAF, Google Cloud Armor or Azure WAF, with no
  cloud SDK.
- **[Alerts](https://terrylinooo.github.io/shieldon.go/guide/alerts.html)**: Slack, Discord and Telegram,
  with flood protection, sent after the response.
- **[Run-time settings and actions](https://terrylinooo.github.io/shieldon.go/guide/configuration.html)**:
  ban, allow and unban addresses, change limits and reorder the stages
  while the site runs.
- **[Storage](https://terrylinooo.github.io/shieldon.go/guide/storage.html)**: MySQL, PostgreSQL or SQLite
  through `database/sql`, any cache for the counters, or memory for a
  single process; [several servers](https://terrylinooo.github.io/shieldon.go/guide/several-servers.html)
  share them.
- **[Frameworks](https://terrylinooo.github.io/shieldon.go/guide/frameworks.html)**: `net/http`, Chi,
  Gorilla, Echo, Gin and Fiber.

## Requirements

- Go 1.24 or newer.
- No third-party module. The SQL stores need a `database/sql` driver that
  you import yourself (for example `modernc.org/sqlite`,
  `github.com/go-sql-driver/mysql` or `github.com/jackc/pgx/v5/stdlib`).

[Installation](https://terrylinooo.github.io/shieldon.go/guide/installation.html#requirements) has the details.

## Quick start

Install the module:

```sh
go get github.com/terrylinooo/shieldon.go
```

Build the stages and the firewall once, at start-up, and wrap your whole
router with the middleware:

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

Behind a CDN or a load balancer, pass `Options.Visitors` built with
`httpx.NewVisitorFactory` (your proxies) or `httpx.ForEdge` (Cloudflare,
AWS, Google, Azure), or with `setup` the `Shieldon.Visitors` that
`trusted_proxies` builds, or every visitor looks like the proxy's
address and the proxy itself gets banned; see
[Installation](https://terrylinooo.github.io/shieldon.go/guide/installation.html#behind-a-cdn-or-a-load-balancer).
Schedule the clean-up of expired bans and counters from a job; see
[Storage](https://terrylinooo.github.io/shieldon.go/guide/storage.html#scheduled-clean-up).

## Choosing the storage

The Quick start news each store and wires it by hand, which stays the way
for anything unusual. Package `setup` builds the same objects from one
configuration instead, as the PHP package's `config/shieldon.php` does
(`database.connection`, `counters.cache_store`): where the tables are, where
the counters are, and where the admin panel keeps its sessions.

| Key | Values | What it holds |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | the firewall's rules, logs, settings and edge state, and the panel's accounts and two-factor policy |
| `database.path` | a directory | the `file` driver's files |
| `database.connection` | the app's `*sql.DB` (code only) | required for `sqlite`, `mysql` and `pgsql`: the module ships no SQL driver, so the app opens the database with the one it imports |
| `database.prefix` | `shieldon_` by default | the SQL tables' prefix |
| `counters.driver` | `database` (default), `cache`, `memory` | the filters', the CAPTCHA's and the panel's sign-in counters; `cache` takes `counters.cache`, a `contracts.Cache` (code only) |
| `panel.sessions.driver` | `database` (default), `cache`, `memory` | the panel's sessions; `cache` takes `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | the panel's options |

`memory` keeps everything in the process: for tests and demos only, a
restart forgets every ban, log and account (with it, the counters and
sessions default to `memory` too). `file` needs no driver: the panel's
accounts and two-factor policy are JSON files in the directory, the
counters and sessions a file cache in it; the firewall's rules, logs,
settings and edge state have no file store and stay in memory, so give
them a SQL database where bans must outlive a restart.

Which driver suits which deployment:

| Deployment | `database.driver` | Counters and sessions |
| --- | --- | --- |
| tests, demos | `memory` | `memory` (the default with it) |
| one server | `file` (bans and logs in memory) or `sqlite` | `database` (the default) |
| several servers behind a load balancer | `mysql` or `pgsql`, which every server reaches | `database`, or `cache` over a Redis every server shares |

`file` and `sqlite` are one host's: with several servers each would keep
its own bans, logs, settings, counters and sessions (and with `file` its
own accounts). [Running on several servers](https://terrylinooo.github.io/shieldon.go/guide/several-servers.html)
says what else must be shared.

The configuration comes from JSON (`setup.LoadConfig`, snake_case keys),
from code (`setup.Config`, the only way to give a connection or a cache),
or from the environment: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`,
`SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`,
`SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`,
`SHIELDON_PANEL_SECRET_KEY` and `SHIELDON_PANEL_SESSION_MINUTES`. A key
the configuration sets wins over its variable, and the variable over the
default (`cfg.WithEnv(os.Getenv)`): the code says what it says, the
deploy says the rest. `setup.Build` checks it, naming the key at fault
(`database.connection is required for driver mysql: ...`), and returns
the stores, the Firewall and the panel built over them; nothing is
global. `Migrate` creates every table they need, the panel's included,
and can run on each deploy. `database.prefix` names the SQL tables only,
so it is refused with `memory` and `file`; an empty `SHIELDON_DB_PREFIX`
counts as unset, so no prefix at all is given in JSON (`"prefix": ""`) or
code. `panel.session_minutes` 0 (or unset) is the default, 30.

A SQLite file, opened with the app's driver:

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

### The stages the firewall runs

`Shieldon.Firewall()` runs the stages of `Config.Firewall.Stages` (code
only), as the PHP package runs `shieldon.stages`: in their order and
switched on, with every other built-in stage offered switched off and the
components built in the panel switched off, and the order and switches
the panel's Rule components page stores over them. Nothing is built ahead:

- `pipeline.Builtin(pipeline.IDIP)` and the other built-in ids are built
  by Shieldon from the settings in force (`rules.ip.deny`,
  `filters.frequency.per_minute`, ...) and the configured stores, so a
  built-in stage switched on in the panel works with no code of the app's.
  `nil` stages are `pipeline.DefaultStages()`, the PHP package's: the IP
  rule, the stored rules, the trusted crawlers, the honeypot, the scanner
  probes, the user agent and header rules and the frequency filter.
- `pipeline.Instance(stage)` is a stage the app built; `pipeline.Lazy((*GeoRule)(nil), factory)`
  one built by `factory` only while it is switched on, described meanwhile
  by its type. `Overrides` (by id) build a built-in stage the app's way.
- `Traps` (the honeypot's trap file), `Routes`, `ProbeGroups`,
  `TrustedBots`, `TrustedBotLimits` (the trusted crawlers' DNS lookups a
  minute and how long an outcome is remembered), `HeaderDeny` and
  `Resolver` are what the built-in stages need beyond the settings.

The firewall reads the stored layout and settings for every request (one
read of the settings table; the settings are not cached), and builds the
stages switched on again only when a setting or a component switched on
changed: a switch flipped in the panel is in force from the next request
on, in every process that shares the database, with no restart, and a
stage switched off is never built. Each request costs that read, a read
of the components switched on (when any is), and a SHA-256 of the
settings as the version stamp; a request meeting the stages in force
takes no lock, and the requests meeting a new version wait for its one
build (a slow factory of the app's holds them while it runs). The Rule
components page's dry run builds the stages it tries as the firewall
does, so it calls a `pipeline.Lazy` factory for each trial: a factory
must not act on the world.

The panel and the firewall share their stores: `Config.Panel.Firewall`'s
`Rules`, `Logs`, `Settings` and `EdgeState`, when given, replace the
configured ones everywhere (`Shieldon`'s fields, the catalog, the
firewall), and `setup.Build` refuses a `Panel.Firewall.Catalog` or a
`Panel.Firewall.Pipeline` (give the app's own stages in
`Config.Firewall.Stages`, `pipeline.Instance` for one built already).
`panel.New` likewise reads the settings through its `Firewall.Catalog`'s
loader, and refuses a `Firewall.Settings`, `Firewall.Rules`,
`Firewall.Defaults` or `Firewall.Schema` other than the catalog's. (The Rule components page of this
preview shows, checks and tries the layout; its saving comes with the
panel's changes, and until then `actions.ArrangePipeline` stores a
layout as the page will.) The components built in the panel are
kept in memory for now (`Config.Firewall.Components`, any
`components.Repository`): the store every server shares comes with the
panel's component editor.

A pipeline built by hand (`inspection.NewInspectionPipeline`, the Quick
start) still runs, as built (with `shieldon.NewFirewall`, not
`Shieldon.Firewall`): the panel's order and switches do not reach it,
and the System page says so when `panel.New` is given it
(`panel.Firewall.Pipeline`, without `setup`'s `PanelOptions`, which
refuses one). A catalog's pipeline (`Shieldon.Pipeline()`)
is not one: give the panel its catalog (`panel.Firewall.Catalog`), which
`Shieldon.PanelOptions` does.

MySQL with the app's connection, the rest in a JSON file
(`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

The counters and the panel's sessions in a Redis every server shares (any
`contracts.Cache`: Get, Set with a TTL, Delete), the tables in PostgreSQL:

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

With no SQL driver at all, the `file` driver from the environment alone:
`SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

The command line reads the same configuration (`--config <file.json>` and
the variables): `shieldon migrate` creates the tables, `shieldon admin`
manages the panel's accounts where the configuration keeps them. It links
no SQL driver, so it opens the `memory` and `file` drivers only; for a SQL
database, run `setup.Command` from a small program of the app's, which
links its driver and gives the connection:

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

With `Config`, the command reads no environment variable itself: give it
what the server builds from. On a terminal (`os.Stdin`), the password is
asked for twice with the echo off, as with `shieldon admin`; piped in, it
is the first line.

## Admin panel (preview)

Package `panel` serves the admin panel of the PHP package: the same React
frontend (built and compiled into the package, so you never need Node)
and, stage by stage, the same API, as
[contracts/panel](contracts/panel/README.md) describes it. This preview
serves the pages, signing in (a password, then a TOTP code or a
recovery code when two-factor authentication is on, with the contract's
sign-in throttle), sudo mode, the Account page (the password,
two-factor setup and recovery codes), and, to read, the Dashboard, Rules,
Logs, Audit log, Users, Settings, System, Edge firewalls (with each
provider's blocklist, its connection test, and the edge networks'
ranges) and Rule components pages (the pipeline, the order check, a dry
run of a sample request, the scanner probes and their tester). Changing
rules, settings, components and accounts from the panel, and the other
pages, come in the next stages. The pages speak of this port, not of the
PHP package: its configuration and code, its `SHIELDON_*` variables and
`shieldon migrate`, in all 15 languages ([PANEL.md](PANEL.md), "The
frontend's own words"); the MCP server and the REST API are not in this
port yet, and the pages say so.

The login page, before the first Owner exists, still shows the PHP
package's command (`php artisan shieldon:admin create`), which the
frontend writes itself; this port's is `shieldon admin create`, below.

The panel has accounts of its own, kept in a file
(`panel.FileAccountStore`), in the app's SQL database
(`panel.SQLAccountStore`, the `shieldon_panel_users` table) or any
`panel.AccountStore`. Create the first Owner with the command line,
never from the web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` sets a new password, `reset-2fa` turns
two-factor authentication off, `list` shows the accounts; the accounts
are where the configuration keeps them ("Choosing the storage"), or in
the file of `--accounts`, which defaults to `$SHIELDON_PANEL_ACCOUNTS`.)
The `Panel` method of what `setup.Build` returns builds the panel over
the configured stores; by hand:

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

The pages read the firewall from `panel.Options.Firewall`: give it the
same `Rules`, `Logs`, `Settings` and `EdgeState` the middleware uses,
and the `Catalog` of the stages the firewall runs, so the panel shows
what the firewall does and its order and switches are in force.
`setup.Build`'s `PanelOptions` fills the four stores, the `Catalog`
(`Shieldon.Catalog`, the one `Shieldon.Firewall` runs) and the
`Environment` (each field the app leaves empty; the app's own
`Environment.Checks` run after the configuration's) from the
configuration. `TrustedEdge` and the edge's ranges come from the visitor
factory (`trusted_proxies`, `Shieldon.Visitors`), and `TrustedBots` from
the trusted crawlers stage the catalog runs. The rest is the app's to
set, as only it knows them: `Disabled`, `LogsDisabled`,
`CaptchaDrivers`, `EdgeHTTP`:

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
 The System page describes the install in Go's terms: the
Go version and platform, the `SHIELDON_*` environment variables, where
each kind of data is kept, and health checks (the database answers, each
store reads, the stored credentials open, the pipeline's order, the edge
firewalls, an Owner can sign in). The audit log records every sign-in
and account change, in memory (the newest 10000 entries) or in the
`shieldon_panel_audit` table (`panel.SQLAuditStore`, for a panel
reachable from the internet); `Prune(ctx, before)` deletes the older
entries.

Behind a proxy or a load balancer, give the panel the middleware's
visitor factory (`Options.Visitors`), so the sign-in throttle and the
last sign-in see the client's address. With several servers, keep the
accounts and the sessions where every server sees them, in the app's
database, and share the counters (`Options.Counters`):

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

`shieldon admin` opens the `file` and `memory` drivers and account files;
for accounts in SQL, run `setup.Command` (above) or `panel.AdminCommand`
over `SQLAccountStore` from a program that links your driver. [PANEL.md](PANEL.md) says how the frontend
is copied from the PHP repository, built and checked, what differs from
PHP, and how the contract's cases and screenshots are replayed.

## Documentation

The [documentation index](https://terrylinooo.github.io/shieldon.go/guide/) describes each guide. The
API reference is on [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Getting started:** [Installation](https://terrylinooo.github.io/shieldon.go/guide/installation.html),
  [How it works](https://terrylinooo.github.io/shieldon.go/guide/how-it-works.html),
  [Configuration](https://terrylinooo.github.io/shieldon.go/guide/configuration.html),
  [The middleware](https://terrylinooo.github.io/shieldon.go/guide/middleware.html),
  [Frameworks](https://terrylinooo.github.io/shieldon.go/guide/frameworks.html).
- **Protection:** [Rule components](https://terrylinooo.github.io/shieldon.go/guide/rule-components.html),
  [Honeypot](https://terrylinooo.github.io/shieldon.go/guide/honeypot.html),
  [Scanner probes](https://terrylinooo.github.io/shieldon.go/guide/scanner-probes.html),
  [Ban requests made for other sites](https://terrylinooo.github.io/shieldon.go/guide/cross-site-bans.html),
  [The JavaScript cookie](https://terrylinooo.github.io/shieldon.go/guide/javascript-cookie.html),
  [CAPTCHA drivers](https://terrylinooo.github.io/shieldon.go/guide/captcha.html).
- **Operations:** [Alerts](https://terrylinooo.github.io/shieldon.go/guide/alerts.html),
  [Edge firewalls](https://terrylinooo.github.io/shieldon.go/guide/edge-firewalls.html),
  [Storage](https://terrylinooo.github.io/shieldon.go/guide/storage.html),
  [Running on several servers](https://terrylinooo.github.io/shieldon.go/guide/several-servers.html),
  [Known limitations](https://terrylinooo.github.io/shieldon.go/guide/known-limitations.html).
- **Beyond the middleware:** [Extending](https://terrylinooo.github.io/shieldon.go/guide/extending.html),
  [Without the middleware](https://terrylinooo.github.io/shieldon.go/guide/without-middleware.html).
- **The port:** [PORTING.md](PORTING.md) maps every PHP file to its Go
  counterpart and lists every intentional difference from PHP;
  [PANEL.md](PANEL.md) does the same for the admin panel.

## Also available for

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), the
  original, with a Laravel integration and an admin panel
  ([documentation](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Development

```sh
scripts/check.sh
```

runs every gate: gofmt, go vet, staticcheck, the architecture test, the
test suite with `-race`, and a 100.0% statement coverage check. It must
pass before any change lands. The toolchain version is pinned in
`mise.toml`. [CHANGELOG.md](CHANGELOG.md) lists the changes per release.

## Author

Created by **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (English)](https://terryl.in/en/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## License

MIT
