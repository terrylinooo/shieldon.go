# The middleware

[All documentation](README.md)

Package `github.com/terrylinooo/shieldon.go/middleware` runs the firewall
in front of any `net/http` handler. `middleware.New` returns a
`func(http.Handler) http.Handler`, the shape every Go router takes; see
[Frameworks](frameworks.md). This page covers what it does with each
verdict, its options, the client's address behind a proxy, sessions, the
pages and their look, and what happens when a store is down.

- [What it does](#what-it-does)
- [Options](#options)
- [Behind a CDN or a load balancer](#behind-a-cdn-or-a-load-balancer)
- [Sessions](#sessions)
- [The pages](#the-pages)
- [When the firewall cannot decide](#when-the-firewall-cannot-decide)
- [Alerts after the response](#alerts-after-the-response)

## What it does

Build the firewall once, at start-up ([Installation](installation.md#protect-your-routes)
shows a complete program), then wrap your handler:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

For every request, the middleware builds the `Visitor`, runs it through
the firewall and acts on the verdict:

| Verdict | Response |
|---|---|
| allow | Your handler serves the request. |
| challenge | 403 and a page with the CAPTCHA's form. The form posts back to the same URL; a right answer lifts the visitor's temporary ban, starts their counts over and redirects (303) to the URL they asked for. A wrong one shows the form again, saying so. |
| deny | 403 and the block page, with `Retry-After` when the block ends. |
| queue | 503 and the block page ("the site is busy"). |

Without a CAPTCHA (`Options.Captcha` nil), a challenged visitor gets the
block page. The pages are sent with `Cache-Control: no-store` and
`X-Content-Type-Options: nosniff`.

`Retry-After` is sent whenever the verdict's visible context has
`retry_after` (`inspection.ContextRetryAfter`, any integer type): a
timed ban gives it, so it goes with the 403 pages too, on purpose: a
temporary ban ends, and it is the header clients already read for "come
back later". The built-in online limit (`filters.SessionLimitFilter`)
queues with the visitor's position only, so its 503 has no
`Retry-After`; a queueing stage of your own can add one. Internal reason codes (such as `minutely_limit`) are never shown:
they would tell a scraper which limit it hit.

## Options

Only the firewall is required. `New` returns an error wrapping
`middleware.ErrInvalidOptions` when the firewall is nil, or a CAPTCHA is
given without `Challenges`.

| Option | Default | What it does |
|---|---|---|
| `Visitors` | no trusted proxy | Builds the visitor; see [below](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | no session | Returns the request's session id, for the session filters. |
| `Captcha` | none | The CAPTCHA a challenged visitor solves; see [CAPTCHA drivers](captcha.md). |
| `Challenges` | none | A `middleware.ChallengeResolver` that checks the answers: `actions.NewResolveChallenge(...)`, or your own wrapped around it. Required with `Captcha`. |
| `FormOptions` | English, no nonce | The CAPTCHA's language, the page's CSP nonce and translated texts, per request. |
| `Render` | `middleware.DefaultRender` | Writes the block and challenge pages. |
| `Alerts` | none | `alerts.DeferredAlerts`: the request's ban alerts are sent once your handler has returned and the response is flushed. |
| `Skip` | none | Lets a request through uninspected when it returns true (a health check, your own admin pages). |
| `FailOpen` | false | Lets a request through when it cannot be inspected; see [below](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | The largest answer body read. |
| `Logger` | `slog.Default()` | Receives what goes wrong: a store, a CAPTCHA, a page. |

The middleware starts no goroutines and keeps no state of its own: the
counts, bans and used CAPTCHA tokens are in the stores you give the
stages, so it is safe for concurrent use and works the same on several
servers that share those stores ([Storage](storage.md)).

## Behind a CDN or a load balancer

By default the client is `r.RemoteAddr`. Behind a proxy, every request
comes from the proxy: every ban falls on it, and so on everyone. Tell the
middleware which proxies to trust:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Edge | Header read |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (CloudFront's origin-facing ranges) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, less the load balancer's own address |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (never the client-writable `X-Azure-ClientIP`) |

A header is only read when the connection comes from a trusted address,
so a client that reaches the server directly cannot name its own
address. To use fresher edge ranges than the shipped ones, write them with
`httpx.WriteEdgeRanges` from a scheduled job, read them with
`ranges := httpx.LoadEdgeRanges(edge, directory)` and pass `&ranges` as
`ForEdge`'s second argument.
[Edge firewalls](edge-firewalls.md#the-real-client-ip-behind-an-edge)
has the details.

Do not put a router's "real IP" middleware (such as Chi's
`middleware.RealIP`) in front of Shieldon: it rewrites `r.RemoteAddr`
from headers any client can send.

## Sessions

The session filters (`filters.MultiSessionFilter`,
`filters.SessionLimitFilter`) count by session id. Give the middleware a
function that reads it, from your session library or a cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

The session middleware, if it sets the cookie, must run before
Shieldon's. A request without a session counts as a new one each time,
so keep the frequency filter in front of the session filters.

## The pages

`DefaultRender` writes plain English pages with `html/template`. For your
site's look and languages, pass a `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

A `Page` holds the status, the verdict, the visitor, `Retry` (the last
answer failed), `RetryAfter` (seconds, or 0), `Lang`, `Nonce`, and for
the challenge page the CAPTCHA's `Form` and `Styles`:

- `Form` goes inside `<form method="post">`, with a hidden
  `middleware.ChallengeField` (`shieldon_challenge`) input and a submit
  button. It is HTML the CAPTCHA escaped; in `html/template`, convert it
  with `template.HTML(page.Form)`.
- `Styles` (the slider's) go in a `<style>` in the page's `<head>`, with
  the nonce when there is one (`template.CSS(page.Styles)`).
- Show the visitor only `page.Verdict.VisibleContext()` (the time to wait,
  a queue position), never `Context()` or `Detail()`, which can describe
  your rules.

`FormOptions` sets the CAPTCHA's language (`Locale`, such as `zh_TW`),
the page's CSP nonce and the CAPTCHA's texts per request; the same
language and nonce are passed to the page. A render that fails is logged
and replaced by a plain text page with the same status.

## When the firewall cannot decide

When the request cannot be inspected (the database is down, the visitor
cannot be built), the error is logged and the visitor gets 503: the
firewall fails closed, as PHP's lets the error stop the request.
`FailOpen: true` lets such requests through to your handler instead; it
keeps the site up during an outage of the stores, at the cost of no
protection while it lasts.

`FailOpen` does not cover a challenge. A CAPTCHA that cannot draw its
form, or a rule store that fails while an answer is checked, is logged
and answered with 503 whatever `FailOpen` says: failing open there would
let a challenged visitor past the challenge. A CAPTCHA provider that
cannot be reached while an answer is checked (reCAPTCHA, Turnstile)
counts as a wrong answer, so the visitor sees the form again with a
403.

## Alerts after the response

With `Options.Alerts` set to an `alerts.DeferredAlerts` whose listeners
are on the firewall's dispatcher, the ban alerts of a request are held
and sent once your handler has returned. When a request has alerts to
send, the middleware flushes the response first, so the visitor whose
request caused the ban has the page before Slack or Telegram is called
(PHP calls `fastcgi_finish_request()` for the same reason). Behind a
`ResponseWriter` that cannot flush (a wrapper that hides
`http.Flusher` and has no `Unwrap`), the client waits for the channels.
See [Alerts](alerts.md).

## See also

- [Frameworks](frameworks.md): the middleware in Gin, Echo, Chi and more.
- [Without the middleware](without-middleware.md): a handler of your own.
- [How it works](how-it-works.md): the stages and the verdicts.
