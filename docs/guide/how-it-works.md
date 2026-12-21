# How it works

[All documentation](README.md)

This page explains what Shieldon does with a request: the terms it uses,
the layers, the inspection pipeline every request goes through, the verdicts it can
reach, the rules and filters that reach them, and the bans that follow.

## Terms

| Term | Meaning |
|---|---|
| Stage | One step of the inspection pipeline: a rule or a filter (`inspection.Stage`). |
| Rule | A stage that decides from what the request looks like (its address, user agent, headers, path). Package `inspection/checks`. |
| Filter | A stage that decides from how the client behaves over time (its counts). Package `inspection/filters`. |
| Verdict | What a stage decides: allow, deny, challenge or queue (`inspection.Verdict`). |
| Blocked | A request that got any verdict but allow. |
| Trusted crawler | A search engine crawler (Google, Bing and others) verified by DNS. |
| Temporary ban | A ban that starts when a stage (usually a filter) challenges a visitor; it ends after a while, or when the visitor solves the CAPTCHA. |
| Permanent ban | A ban that never ends on its own and that a CAPTCHA cannot lift: an escalated ban, a manual ban without an expiry, or a stage-requested ban without one. These, and manual bans with an expiry, are pushed to the [edge firewalls](edge-firewalls.md). |
| Manual ban | A ban made with `actions.BanIP`, with or without an expiry. A CAPTCHA cannot lift it. |
| Stage-requested ban | A ban a stage asks for when it denies, such as the honeypot's: for a day by default, or without an expiry. |

## The layers

![Shieldon's layers: requests pass the edge blocklist (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) which drops banned clients, then your Go app's firewall middleware and inspection pipeline returning allow, deny 403, challenge CAPTCHA or queue 503; bans that expire stay in the app while permanent bans (by escalation, off by default) and manual bans are pushed to the edge.](../images/layers.svg)

Shieldon runs inside your app, in front of your handlers. A suspicious
client gets a CAPTCHA and a temporary ban; one that keeps going can be
banned for good, and permanent bans can be pushed out to your
[edge firewall](edge-firewalls.md), so the client is dropped before it
reaches your servers.

## The inspection pipeline

![How a request moves through the inspection pipeline: the stages run in order, the IP rule and the stored rules first, then the trusted crawlers, the honeypot, the scanner probes and the other rules, then the filters; the first stage that returns a verdict decides; allow lets the request through to the app, deny answers 403, challenge shows a CAPTCHA and starts a temporary ban, queue answers 503; a request no stage decides is allowed.](../images/pipeline.svg)

Each request becomes an `inspection.Visitor` (address, user agent,
headers, session, method, path), built by `httpx.VisitorFactory`. The
`shieldon.Firewall` runs it through the `inspection.InspectionPipeline`:
the stages you built, in the order you gave them. The first stage that
returns a verdict decides; a visitor that passes every stage is allowed
(`Verdict.Undecided()` reports that case).

The order the PHP project ships, which is a good start:

| Stage | Constructor | What it decides from |
|---|---|---|
| IP rule | `checks.NewIPRule` | IP allow and deny lists (addresses and CIDR ranges). |
| Rule list | `checks.NewRuleListRule` | The allows and bans stored in the rule store. |
| Trusted crawlers | `checks.NewTrustedBotRule` | Search engines, verified by reverse and forward DNS. |
| Honeypot | `checks.NewHoneypotRule` | A request for a [decoy URL](honeypot.md). |
| Scanner probes | `checks.NewProbeRule` | A path [vulnerability scanners](scanner-probes.md) try. |
| User agent | `checks.NewUserAgentRule` | Fragments of user agents to deny. |
| Headers | `checks.NewHeaderRule` | Header values to deny, headers a request must have. |
| Reverse DNS | `checks.NewRDNSRule` | The client's reverse DNS name. Off in PHP's defaults. |
| Frequency | `filters.NewFrequencyFilter` | Requests per second, minute, hour and day. |
| Cookie | `filters.NewCookieFilter` | Whether the client ran a script that sets a cookie. |
| Referer | `filters.NewRefererFilter` | Requests without a `Referer`. |
| Sessions per client | `filters.NewMultiSessionFilter` | Distinct sessions per client. |
| Visitors online | `filters.NewSessionLimitFilter` | Visitors online at once. |

Keep the rules before the filters: an allowed IP or a trusted crawler
skips every stage after its rule. A stage you do not build costs nothing.
`pipeline.Judge` checks a layout and warns about the mistakes PHP's panel
warns about (a stage that bans placed above one that allows, say); see
[Rule components](rule-components.md).

## Verdicts

| Verdict | Constructor | What the visitor gets from the [middleware](middleware.md) |
|---|---|---|
| allow | `inspection.Allow` | Your handler. |
| deny | `inspection.Deny` | A 403 page. |
| challenge | `inspection.Challenge` | A 403 page with a [CAPTCHA](captcha.md). Solving it lifts the visitor's temporary ban, starts their counts over and sends them back to the page they asked for. |
| queue | `inspection.Queue` | A 503 page saying the site is busy (the online limit). |

`Verdict.VisibleContext()` is what a visitor may see (`retry_after`, a
queue `position`); `Context()` and `Detail()` may describe your rules and
are for your logs only. Test a verdict with `IsAllowed()`, not by
comparing it with a value of your own: a request no stage decides is an
allow whose reason is empty.

## Rules

- **IP rule**: IPv4 and IPv6 addresses and CIDR ranges. The allow list
  wins; `denyAll` denies everyone not allowed.
- **Rule list**: the allows and bans in the rule store (manual allows
  and bans, temporary bans, the bans stages asked for).
- **Trusted crawlers**: Google, Bing, Yahoo, Yandex, Facebook and Twitter
  (`checks.DefaultTrustedBots()`), and any crawler you add, verified by
  reverse and forward DNS. A trusted crawler is allowed; impostors using
  its user agent are denied. Each outcome is remembered per address, and
  new addresses are verified within a lookup budget per client and in
  all, so a flood of fake crawlers cannot hold every request in DNS
  lookups. Give it a `dns.CachedResolver` over `dns.SystemResolver`.
- **Honeypot**: bans a client that requests a decoy URL; see
  [Honeypot](honeypot.md).
- **Scanner probes**: denies the paths scanners try, such as `/.env` or
  `/wp-login.php`, and bans a client that keeps trying; see
  [Scanner probes](scanner-probes.md).
- **User agent**: fragments of user agents to deny (SEO crawlers and
  archivers, say), and optionally an empty user agent.
- **Headers**: header values to deny, and headers every browser sends
  that a request must have.
- **Reverse DNS**: denies hostnames under the domains you list, and
  optionally clients without a hostname or whose hostname does not
  resolve back. It looks up DNS on every new address with no lookup
  budget, so use it only behind something that bounds that, such as a
  CDN or a proxy's rate limit.

## Filters

Filters count what each client does, and challenge a client over a
limit:

- **Frequency**: requests per second, minute, hour and day. Each limit
  is a `*int` in `filters.FrequencyConfig`; nil turns it off, and
  `DefaultFrequencyConfig()` sets none, so set those you want. The PHP
  project's defaults are 5, 60, 1,000 and 5,000.
- **Cookie**: a cookie set by JavaScript. Print `CookieFilter.Script(nonce)`
  in your pages' `<head>`; a client that never runs it is challenged. See
  [The JavaScript cookie](javascript-cookie.md).
- **Referer**: requests without a `Referer`.
- **Sessions per client**: distinct sessions per client (the middleware's
  `SessionID` option).
- **Visitors online**: visitors online at once. Instead of a challenge, a
  visitor over the limit is queued (a 503). Visitors are counted by
  session, so a bot that drops its session cookie takes a new seat per
  request: keep the frequency filter in front.

A client is an IPv4 address or an IPv6 network (`/64` by default,
`IPv6Prefix` in each filter's config). The counts are kept in the
counter store, which every server must share ([Storage](storage.md)).

## Bans

- **Temporary bans** (`rules.NewTemporaryBans`, passed with
  `shieldon.WithTemporaryBans`). A visitor a stage challenges is banned
  for the seconds you give (an hour in PHP's defaults) and sees the
  CAPTCHA on every request until they solve it or the ban ends. Without
  it, the challenge lasts only as long as the window that tripped.
- **Escalation** (off by default, as in PHP). Pass
  `rules.DefaultEscalation()` (or `rules.NewEscalation`) to
  `checks.NewRuleListRule`: a banned visitor that keeps sending requests
  in quick succession (10 requests, each at most 5 seconds after the
  last; a pause of 1,800 seconds starts over) is banned for good. It
  costs one write per request from a banned visitor. Turn it on with
  care: people trip it too (someone reloading the challenge page, a
  single-page app firing several requests per view, many users behind
  one address).
- **Manual bans** are made with `actions.BanIP`; a CAPTCHA cannot lift
  them. `actions.UnbanIP` lifts one, `actions.AllowIP` allows an address.
- **Bans a stage asks for.** The [honeypot](honeypot.md) and the
  [scanner probes](scanner-probes.md) ban the client themselves; a stage
  of your own can too, by returning
  `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (or
  `inspection.BanForGood()`). They are stored by the `rules.RequestedBans`
  you pass with `shieldon.WithRequestedBans`.

Bans are read by the rule list stage. Without it, temporary bans are
still stored but nothing acts on them. Permanent bans can be pushed to
the [edge firewalls](edge-firewalls.md).

## Events

The firewall and the actions dispatch events (package `events`):
`VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`,
`IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`,
`ExpiredPruned`, `SettingsUpdated` and `EdgeSynced`. Pass a
`dispatch.EventDispatcher` with `shieldon.WithEvents`, and listen with
`dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

To keep a log of blocked requests as PHP's panel does, write them with a
`logs.Repository` (the SQL one is `sqlstore.NewLogRepository`) from
such a listener.

## See also

- [The middleware](middleware.md) and [Frameworks](frameworks.md).
- [Configuration](configuration.md): run-time settings and actions.
