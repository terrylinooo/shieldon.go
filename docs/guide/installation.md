# Installation

[All documentation](README.md)

This page installs Shieldon in a Go application: the requirements, the
module, its tables, the middleware around your router, the client's
address behind a CDN or a load balancer, the scheduled clean-up, a quick
check that it works, and what to do after an update.

## Requirements

- Go 1.24 or newer.
- No third-party module: Shieldon depends on the standard library only.
- A database for the rules (bans and allows), the counters and the logs:
  MySQL (or MariaDB), PostgreSQL or SQLite, through `database/sql` and a
  driver you import yourself, for example `modernc.org/sqlite`,
  `github.com/go-sql-driver/mysql` or `github.com/jackc/pgx/v5/stdlib`.
  A single process can keep everything in memory instead
  ([Storage](storage.md#in-memory)).
- On several servers, stores that every server shares; see
  [Running on several servers](several-servers.md).

## Install the module

```sh
go get github.com/terrylinooo/shieldon.go
```

The import path is `github.com/terrylinooo/shieldon.go`; its root
package is named `shieldon`. The API reference is on
[pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Create the tables

`sqlstore.NewSchema(db).Create(ctx)` creates the tables, with the table
prefix you give `sqlstore.NewDatabase`. Run it when installing, and again
after an update: it adds what is missing and leaves the rest alone. The
tables are the PHP project's, with the same names and columns, so a PHP
and a Go service can share them. `Schema.Statements()` returns the SQL,
for a migration tool of your own.

## Protect your routes

Build the stores, the stages and the firewall once, at start-up, and wrap
your whole router with the middleware:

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

- The pipeline runs the stages in the order you give them: rules first,
  then filters. [How it works](how-it-works.md#the-inspection-pipeline)
  lists every stage in the order the PHP project ships them, and
  [Configuration](configuration.md) each one's options.
- `127.0.0.1` is on the IP allow list here, so the requests you send from
  the machine itself are never inspected further. Leave it out to try
  the limits locally.
- Wrap the whole router, not single routes: the
  [scanner probes](scanner-probes.md) and the [honeypot](honeypot.md)
  catch requests for paths no route serves. [Frameworks](frameworks.md)
  shows Chi, Gorilla, Echo, Gin and Fiber.
- The firewall fails closed: when a store is down, the visitor gets a
  503 ([The middleware](middleware.md#when-the-firewall-cannot-decide)).

## Behind a CDN or a load balancer

By default the client is `r.RemoteAddr`. Behind a proxy every request
comes from the proxy, so every ban falls on it, and on everyone. Before
you go live behind one, pass `Options.Visitors` built with
`httpx.NewVisitorFactory` (your own proxies) or `httpx.ForEdge`
(Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[The middleware](middleware.md#behind-a-cdn-or-a-load-balancer) lists
each edge and the header it reads.

## Schedule the clean-up

Expired bans, old logs and expired counters are never removed on
requests. Run the clean-up from a scheduled job, on one server, for
example daily:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` is `sqlstore.NewLogRepository(db)`; see
[Storage](storage.md#scheduled-clean-up).

## Check the setup

Start the program without `127.0.0.1` on the allow list and with a
secret in `SHIELDON_CAPTCHA_SECRET`, then send six requests within a
second:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

The first five answer `200`; the sixth gets `403` and the CAPTCHA page,
and so does every request for the next hour, until the CAPTCHA is solved
in a browser. The address is in the rules table as a temporary ban.

## After updating Shieldon

Read [CHANGELOG.md](../../CHANGELOG.md) for the release, then run
`sqlstore.NewSchema(db).Create(ctx)` again (it adds what the new release
needs). Every server must run the same version: they share the tables
and the counters.

## See also

- [How it works](how-it-works.md): the stages, the verdicts and the bans.
- [The middleware](middleware.md): its options, sessions and pages.
- [Configuration](configuration.md): each stage's options and the
  run-time settings.
