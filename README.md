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
> `Firewall` itself. Storage, settings, actions, CAPTCHA, alerts, edge sync
> and the middleware come in later stages. See [PORTING.md](PORTING.md) for
> the plan and the status of every PHP file.

- Module: `github.com/terrylinooo/shieldon.go`
- Go: 1.24 or newer
- Dependencies: none (standard library only)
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
