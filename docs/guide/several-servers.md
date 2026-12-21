# Running on several servers

[All documentation](README.md)

Shieldon runs the same in one process and on several app servers, VMs or
containers behind a load balancer, provided they share the state below.
This page lists what state lives where, what must be shared, what breaks
when it is not, and how to run the scheduled jobs and trust the proxies
across servers.

One process needs nothing of this: the in-memory stores work there
([Storage](storage.md#in-memory)).

## In short

Behind a load balancer, every server must share the rule store, the
counter store, the CAPTCHA secrets and the trap file. Otherwise each
server counts on its own, and a client spreading its requests over them
slips under the limits. Run the scheduled jobs (clean-up, edge sync,
alert summaries) on one server only.

The middleware starts no goroutines and keeps no state of its own, and
the stages keep theirs in the stores you give them, so nothing else needs
sharing.

## What state lives where

| State | Where | Shared by |
|---|---|---|
| Rules (bans, allows, temporary bans and their escalation attempts) | the rule store, `sqlstore.NewRuleRepository` (`<prefix>rules`) | the database |
| Logs | the log store, `sqlstore.NewLogRepository` (`<prefix>logs`), if you write them | the database |
| Run-time settings, the stage order and switches | the settings store, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | the database; each server must rebuild its stages when they change |
| Edge sync state (last run, entries held) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | the database |
| Filter counters (frequency, cookie, referer, sessions), the probes counted before a ban, the online visitors, used CAPTCHA tokens, the slider's miss limit, the trusted crawlers' lookup budgets, the alert throttle | the counter store (`contracts.CounterStore`): `sqlstore.NewCounterStore` or `cachestore.NewCounterStore` | the database, or a shared cache |
| DNS answers for the trusted crawler and rDNS rules | `dns.CachedResolver` over any `contracts.Cache` | nothing needed: a per-server cache only looks up again |
| Session id (the session filters count by it) | your session cookie; the counts are in the counter store | a session id every server reads the same way |
| CAPTCHA tokens | the visitor's form, signed with the driver's secret | the same secret on every server |
| Slider backgrounds' scaled copies | in the process, and in `SliderOptions.CacheDirectory` on each server's own disk | nothing needed: each server decodes a picture once |
| Honeypot trap file | the file `honeypot.NewTrapFile` reads, deployed with the app | the deploy: every server gets the same file |

The image, proof-of-work and slider CAPTCHAs keep nothing in a session:
their tokens are signed for the visitor's IP and marked as used in the
counter store, so a token issued by one server is accepted by another
only when every server has the same secret and the same counter store.
reCAPTCHA and Turnstile are verified with the provider.

## What must be shared

- **One database** for the rules, the settings and the edge state. Run
  `sqlstore.NewSchema(db).Create(ctx)` once per release, from a deploy
  step, rather than from every server at start-up.
- **One counter store.** `sqlstore.NewCounterStore` on the shared
  database is exact; `cachestore.NewCounterStore` over a shared Redis or
  Memcached (a small `contracts.Cache` adapter) is faster, but a cache has
  no atomic increment, so two servers counting at once can lose a count
  now and then. `storage/filecache` is shared by the processes of one
  machine only.
- **The same CAPTCHA secret** on every server
  (`captcha.NewImageCaptcha(secret, ...)` and the other self-hosted
  drivers), kept out of your code.
- **The same `SecretBox` key** (`settings.NewAESGCMBox`) when the edge
  credentials are stored in the settings table.

## What breaks when it is not

- **Counters per server** (`storage.NewInMemoryCounterStore`, or a cache
  per server). Each server counts on its own. An attacker who spreads
  requests over N servers sends N times the limit before a filter trips;
  a CAPTCHA token already used on one server is accepted again on
  another, and each server spends its own trusted crawler lookup budget.
- **Rules per server** (`storage.NewInMemoryRuleRepository`). A ban made
  on one server holds there only, and a solved CAPTCHA lifts the ban on
  one server only.
- **A different CAPTCHA secret on each server.** A token signed on one
  server is refused on another, so a visitor whose answer reaches
  another server fails the challenge.
- **Settings changed without a rebuild.** The firewall holds no
  settings: a server that does not rebuild its stages when the settings
  change keeps the old ones. Listen for `events.SettingsUpdated` on the
  server that made the change, and have the others reload on a timer or a
  message of yours.

## Scheduling

Run each scheduled job on one server, from cron, a Kubernetes CronJob or
a leader of your own:

- The clean-up (`actions.PruneExpired`, the SQL counter store's `Prune`),
  for example daily; see [Storage](storage.md#scheduled-clean-up).
- The edge sync (`edge.Sync` or `actions.SyncEdge`), for example every
  five minutes. Run one sync at a time per list; see
  [Edge firewalls](edge-firewalls.md#running-the-sync).
- The alert summaries (`send.Flush(ctx)`), at least once per throttle
  window, built as the requests build them; see
  [Alerts](alerts.md#the-throttle).

## Trusted proxies behind a load balancer and an edge

Behind a load balancer, every request comes from the load balancer:
trust it in `Options.Visitors` with `httpx.NewVisitorFactory` (its
addresses or subnets), or with `httpx.ForEdge` when an edge such as
Cloudflare is in front of it too, so the client is read from the edge's
header and the load balancer is walked past. An AWS Application Load
Balancer has no published ranges: list its subnets.
[The middleware](middleware.md#behind-a-cdn-or-a-load-balancer) has the
details.

## See also

- [Storage](storage.md): the stores and their contracts.
- [Installation](installation.md#behind-a-cdn-or-a-load-balancer).
