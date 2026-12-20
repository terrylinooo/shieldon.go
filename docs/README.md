# Shieldon for Go: documentation

The guides for running Shieldon in a Go application. Start with
[The middleware](middleware.md) and [How it works](how-it-works.md); the
rest can be read in any order. The project's front page is the
[README](../README.md), and the API reference is on
[pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Getting started

| Document | What it covers |
|---|---|
| [The middleware](middleware.md) | Wrapping a handler, the options, the client's address behind a CDN or load balancer, sessions, the pages, failing closed or open. |
| [Frameworks](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin and Fiber. |
| [How it works](how-it-works.md) | The terms, the inspection pipeline, verdicts, rules, filters and bans. |
| [Without the middleware](without-middleware.md) | Acting on the verdict yourself, in a handler of your own. |

## Protection

| Document | What it covers |
|---|---|
| [CAPTCHA drivers](captcha.md) | Image, proof of work, slider puzzle, reCAPTCHA and Turnstile: what each proves and costs. |
| [Honeypot](honeypot.md) | Decoy URLs hidden in your JavaScript that ban whoever requests one. |
| [Scanner probes](scanner-probes.md) | Denying the paths vulnerability scanners try, and banning those who keep trying. |

## Operations

| Document | What it covers |
|---|---|
| [Alerts](alerts.md) | Ban alerts to Slack, Discord and Telegram, the flood protection, sending after the response. |
| [Edge firewalls](edge-firewalls.md) | Pushing permanent bans to Cloudflare, AWS WAF, Google Cloud Armor or Azure WAF. |
| [Storage](storage.md) | The SQL, cache and in-memory stores, several servers, the scheduled clean-up. |
| [Run-time settings and actions](settings.md) | Banning and allowing addresses, changing limits and the stage order while the site runs. |

## The port

[PORTING.md](../PORTING.md) maps every file of the PHP project's Core to
its Go counterpart and lists every intentional difference from PHP;
[CHANGELOG.md](../CHANGELOG.md) lists the changes per release. The PHP
project's own documentation, for the Laravel integration and its admin
panel, is at <https://terrylinooo.github.io/shieldon/3.x/>.
