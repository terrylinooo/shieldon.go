# Shieldon for Go documentation

The guides for installing, configuring and running Shieldon for Go, a
web application firewall for Go applications: `net/http` middleware with
no dependencies outside the standard library. Start with
[Installation](installation.md) and [How it works](how-it-works.md); the
rest can be read in any order. The project's front page is the
[README](../../README.md), and the API reference is on
[pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

This module is the Go port of the PHP project's Core, the
framework-agnostic part of Shieldon 3.x. The PHP project's admin panel,
REST API, MCP server and Artisan commands belong to its Laravel
integration and are not ported; the actions and settings they call are.

## Getting started

| Document | What it covers |
|---|---|
| [Installation](installation.md) | Requirements, the module, the tables, wrapping your router, the client's address behind a CDN or load balancer, the scheduled clean-up, updating. |
| [How it works](how-it-works.md) | The terms, the inspection pipeline, verdicts, rules, filters, bans and events. |
| [Configuration](configuration.md) | Each stage's options and defaults, run-time settings, the actions, and the pages and their translations. |
| [The middleware](middleware.md) | Its options, sessions, the pages, failing closed or open, alerts after the response. |
| [Frameworks](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin and Fiber. |

## Protection

| Document | What it covers |
|---|---|
| [Rule components](rule-components.md) | Ordering and switching the stages at run time, the order check, components built without code, trying a request. |
| [Honeypot](honeypot.md) | Decoy URLs hidden in your JavaScript that ban whoever requests one. |
| [Scanner probes](scanner-probes.md) | Denying the paths vulnerability scanners try, and banning those who keep trying. |
| [Ban requests made for other sites](cross-site-bans.md) | Why a request a browser made for another site is not banned by default, and the switch that bans it. |
| [The JavaScript cookie](javascript-cookie.md) | Challenging clients that run no JavaScript, and keeping AJAX and API clients working. |
| [CAPTCHA drivers](captcha.md) | Image, proof of work, slider puzzle, reCAPTCHA and Turnstile: what each proves and costs. |

## Operations

| Document | What it covers |
|---|---|
| [Alerts](alerts.md) | Ban alerts to Slack, Discord and Telegram, the flood protection, sending after the response. |
| [Edge firewalls](edge-firewalls.md) | Pushing permanent bans to Cloudflare, AWS WAF, Google Cloud Armor or Azure WAF, and reading the client's address behind an edge. |
| [Storage](storage.md) | The SQL, cache and in-memory stores, and the scheduled clean-up. |
| [Running on several servers](several-servers.md) | What state lives where and what every server must share. |
| [Known limitations](known-limitations.md) | Trade-offs to know about. |

## Beyond the middleware

| Document | What it covers |
|---|---|
| [Extending](extending.md) | Stages, CAPTCHA drivers, settings and stores of your own. |
| [Without the middleware](without-middleware.md) | Acting on the verdict yourself, in a handler of your own, with alerts, the edge sync and the clean-up wired by hand. |

## The port

[PORTING.md](../../PORTING.md) maps every file of the PHP project's Core
to its Go counterpart and lists every intentional difference from PHP;
[CHANGELOG.md](../../CHANGELOG.md) lists the changes per release. The
PHP project's own documentation, for the Laravel integration and its
admin panel, is at <https://terrylinooo.github.io/shieldon/3.x/>.
