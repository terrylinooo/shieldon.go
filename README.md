# shieldon.go

A Go port of [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, a
web application firewall: anti-scraping filters, rate limiting, IP and bot
rules, CAPTCHA challenges, alerts and edge firewall sync.

> **Work in progress.** The foundations (stage 1) are ported: `enums`,
> `contracts`, `clock`, `ipnet`, `dns`, `dispatch`, `access`, `auth`,
> `branding` and `events`. So is detection (stage 2): `httpx` (building a
> visitor from a request, trusted proxies and edge ranges), `inspection`
> (visitor, verdict, stages), `inspection/checks` (IP, header, user agent,
> rDNS, trusted bot, probe, honeypot and rule list rules),
> `inspection/filters` (frequency, cookie, referer and session filters),
> `rules` (stored rules and bans), `probes`, `honeypot`, and the in-memory
> stores of `storage`. Stage 3 adds the panel's components (`components`),
> the pipeline layout, order judge and dry run (`pipeline`) and the
> `Firewall` itself. Stage 4 adds storage: every in-memory store of
> `storage` (counters, rules, logs, settings, edge state), the SQL stores of
> `storage/sqlstore` (MySQL, PostgreSQL and SQLite, same schema as PHP's PDO
> stores), a counter store over any cache (`storage/cachestore`) and a
> file-backed cache for it (`storage/filecache`); the action log (`logs`);
> the dashboard's figures (`queries`); and the edge values the edge state
> stores name (`edge`). Stage 5 adds
> the CAPTCHAs (`captcha`): image, slider and proof-of-work checks drawn
> and verified on the server, reCAPTCHA v2/v3 and Turnstile. Stage 6
> adds the ban alerts (`alerts`): Slack, Discord and Telegram senders that
> post through an injectable `contracts.HTTPClient`, a throttle on the
> shared counter store (one alert per kind and window, then a summary) and
> deferred sending once the response is out. Stage 7 adds edge firewall
> sync (`edge`): the site's permanent bans pushed to a Cloudflare IP list,
> AWS WAF IP sets, Google Cloud Armor address groups or an Azure WAF
> policy's custom rules by reconciliation (`Sync`, `DesiredBlocklist`,
> `Safety`), with the drivers built from settings (`FromSettings`).
> Settings, actions and the middleware come in later stages. See
> [PORTING.md](PORTING.md) for the plan and the status of every PHP file.

- Module: `github.com/terrylinooo/shieldon.go`
- Go: 1.24 or newer
- Dependencies: none (standard library only). The SQL stores need a
  `database/sql` driver that you import yourself, for every dialect,
  SQLite included (for example `modernc.org/sqlite`,
  `github.com/mattn/go-sqlite3`, `github.com/go-sql-driver/mysql` or
  `github.com/jackc/pgx/v5/stdlib`); pass the `*sql.DB` and its dialect to
  `sqlstore.NewDatabase`.
- License: MIT, by Terry Lin
- Homepage: <https://github.com/terrylinooo/shieldon>

The finished port will provide `net/http` middleware
(`func(http.Handler) http.Handler`) that works with Gin, Echo and Chi through
their standard adapters.

## Development

```sh
scripts/check.sh
```

runs every gate: gofmt, go vet, staticcheck, the architecture test, the
test suite with `-race`, and a 100.0% statement coverage check. It must pass
before any change lands. The toolchain version is pinned in `mise.toml`.

## License

MIT. See [LICENSE](LICENSE).
