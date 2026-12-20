# shieldon.go

A Go port of [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, a
web application firewall: anti-scraping filters, rate limiting, IP and bot
rules, CAPTCHA challenges, alerts and edge firewall sync.

> **Work in progress.** Only the build and quality gates exist so far. See
> [PORTING.md](PORTING.md) for the plan and the status of every PHP file.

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
