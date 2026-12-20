# Shieldon for Go

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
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
so a PHP and a Go service can share them (the sealed credentials of the
settings table excepted: only the side that sealed one can open it,
unless both use the same `SecretBox`). The PHP project's admin panel,
REST API and MCP server are part of its Laravel integration and are not
ported; the actions and settings they call are.

## Features

- **[Rules](docs/how-it-works.md#rules)**: IP allow and deny lists,
  stored bans, user agents, headers and reverse DNS.
- **[Trusted crawlers](docs/how-it-works.md#rules)**: Google, Bing and
  others verified by DNS; impostors are denied.
- **[Behaviour filters](docs/how-it-works.md#filters)**: request rates, a
  JavaScript cookie, the referer, sessions per client and visitors online.
- **[CAPTCHA](docs/captcha.md)**: an image, proof of work or a slider
  puzzle with no third party, or reCAPTCHA and Turnstile.
- **[Honeypot](docs/honeypot.md)**: decoy URLs hidden in your JavaScript
  ban the scanners that request them.
- **[Scanner probes](docs/scanner-probes.md)**: `/.env`, `/wp-login.php`
  and the other paths scanners try are denied, and a scanner that keeps
  trying is banned.
- **[Edge firewalls](docs/edge-firewalls.md)**: permanent bans pushed to
  Cloudflare, AWS WAF, Google Cloud Armor or Azure WAF.
- **[Alerts](docs/alerts.md)**: Slack, Discord and Telegram, with flood
  protection.
- **[Run-time settings and actions](docs/settings.md)**: ban, allow and
  unban addresses, change limits and reorder the stages while the site
  runs.
- **[Storage](docs/storage.md)**: MySQL, PostgreSQL or SQLite through
  `database/sql`, any cache for the counters, or memory for a single
  process.

## Requirements

- Go 1.24 or newer.
- No third-party module. The SQL stores need a `database/sql` driver that
  you import yourself (for example `modernc.org/sqlite`,
  `github.com/go-sql-driver/mysql` or `github.com/jackc/pgx/v5/stdlib`).

## Install

```sh
go get github.com/terrylinooo/shieldon.go
```

## Quick start

Build the stages and the firewall once, at start-up, and wrap your
handler with the middleware:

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
	// Once, when installing, and again after an upgrade (it adds what is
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
[The middleware](docs/middleware.md#behind-a-cdn-or-a-load-balancer).
Schedule the clean-up of expired bans and counters from a job; see
[Storage](docs/storage.md#scheduled-clean-up).

## How it works

![How a request moves through the inspection pipeline: the stages run in order, rules first, then filters; the first stage that returns a verdict decides.](docs/images/pipeline.svg)

Each request becomes a `Visitor` (address, user agent, headers, session,
method, path). The `Firewall` runs it through the inspection pipeline: the
stages in order, rules first (what the request looks like), then filters
(how the client behaves). The first stage that returns a verdict decides:

| Verdict | What the visitor gets |
|---|---|
| allow | Your handler. |
| deny | A 403 page, with `Retry-After` when the block ends. |
| challenge | A 403 page with the CAPTCHA. Solving it lifts the temporary ban, starts the counts over and sends the visitor back to the page they asked for. |
| queue | A 503 page saying the site is busy (the online limit). |

A challenged visitor is banned for a while; one that keeps going can be
banned for good, and permanent bans can be pushed to the edge. See
[How it works](docs/how-it-works.md).

## Frameworks

The middleware is a plain `func(http.Handler) http.Handler`, so it works
with `net/http`'s `ServeMux`, Chi and Gorilla as it is, with Echo through
`echo.WrapMiddleware`, with Fiber through its `adaptor` package, and with
Gin through a few lines of adapter. See [Frameworks](docs/frameworks.md).

## Documentation

The [documentation index](docs/README.md) describes each guide.

- **Getting started:** [The middleware](docs/middleware.md),
  [How it works](docs/how-it-works.md),
  [Frameworks](docs/frameworks.md),
  [Without the middleware](docs/without-middleware.md).
- **Protection:** [CAPTCHA drivers](docs/captcha.md),
  [Honeypot](docs/honeypot.md), [Scanner probes](docs/scanner-probes.md).
- **Operations:** [Alerts](docs/alerts.md),
  [Edge firewalls](docs/edge-firewalls.md), [Storage](docs/storage.md),
  [Run-time settings and actions](docs/settings.md).
- **The port:** [PORTING.md](PORTING.md) maps every PHP file to its Go
  counterpart and lists every intentional difference from PHP.

The API reference is on [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Development

```sh
scripts/check.sh
```

runs every gate: gofmt, go vet, staticcheck, the architecture test, the
test suite with `-race`, and a 100.0% statement coverage check. It must
pass before any change lands. The toolchain version is pinned in
`mise.toml`. [CHANGELOG.md](CHANGELOG.md) lists the changes per release.

## Author

Created by **Terry Lin**: [terryl.in](https://terryl.in) ·
[X (@terrylinooo)](https://x.com/terrylinooo).

## License

MIT. See [LICENSE](LICENSE).
