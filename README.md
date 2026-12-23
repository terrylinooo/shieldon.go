<h1><img src="docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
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
AWS, Google, Azure), or every visitor looks like the proxy's address and
the proxy itself gets banned; see
[Installation](https://terrylinooo.github.io/shieldon.go/guide/installation.html#behind-a-cdn-or-a-load-balancer).
Schedule the clean-up of expired bans and counters from a job; see
[Storage](https://terrylinooo.github.io/shieldon.go/guide/storage.html#scheduled-clean-up).

## Admin panel (preview)

Package `panel` serves the admin panel of the PHP package: the same React
frontend (built and compiled into the package, so you never need Node)
and, stage by stage, the same API, as
[contracts/panel](contracts/panel/README.md) describes it. This preview
serves the pages, signing in (a password, then a TOTP code or a
recovery code when two-factor authentication is on, with the contract's
sign-in throttle), sudo mode, and the Account page: the password,
two-factor setup and recovery codes. The firewall's own pages (rules,
logs, settings...) come in the next stages.

The panel has accounts of its own, kept in a file
(`panel.FileAccountStore`), in the app's SQL database
(`panel.SQLAccountStore`, the `shieldon_panel_users` table) or any
`panel.AccountStore`. Create the first Owner with the command line,
never from the web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` sets a new password, `reset-2fa` turns
two-factor authentication off, `list` shows the accounts; `--accounts`
defaults to `$SHIELDON_PANEL_ACCOUNTS`.) Then mount the panel:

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

Behind a proxy or a load balancer, give the panel the middleware's
visitor factory (`Options.Visitors`), so the sign-in throttle and the
last sign-in see the client's address. With several servers, keep the
accounts and the sessions where every server sees them, in the app's
database, and share the counters (`Options.Counters`):

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, shieldon_panel_sessions
p, err := panel.New(panel.Options{
	SecretKey: key, // the same on every server
	Accounts:  panel.NewSQLAccountStore(d),
	Sessions:  panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
})
```

`shieldon admin` manages the account file; for accounts in SQL, run
`panel.AdminCommand` over `SQLAccountStore` from a program that links
your driver (PANEL.md shows one). [PANEL.md](PANEL.md) says how the frontend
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
