# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- The edge sync as the panel sets it up: `panel.Panel.SyncEdge` runs
  `actions.SyncEdge` over the drivers of `edge.drivers` with the
  credentials stored on the Edge firewalls page, `edge.max_entries`,
  `edge.dry_run` and the exclusions the page shows, and records each
  provider's result for the pages. `panel.Panel.EdgeSyncOnChange` is the
  listener behind `edge.sync_on_change` (PHP `QueueEdgeSync`): on the
  app's event dispatcher it syncs in the background a short while
  (`panel.DefaultEdgeSyncDelay`, 10 s) after a permanent ban, an unban, an
  allow, an escalation, expired rules pruned or an edge or allow-list
  setting changed, one run waiting at a time.
- The verified crawlers are kept off the edge by default: with
  `edge.skip_trusted_bots` on and no `panel.Firewall.TrustedBots`, the
  Edge firewalls page and `SyncEdge` ask the `trusted_bots` stage the
  catalog runs (`IsVerified`).
- One source for the client's address: `setup.Config.TrustedProxies`
  (`trusted_proxies.preset`, `SHIELDON_TRUSTED_PROXY_PRESET`; `proxies`;
  `ranges_dir`) builds `setup.Shieldon.Visitors`, the visitor factory the
  middleware and the panel share; `httpx.VisitorFactory.Edge` and
  `EdgeRanges` say what `httpx.ForEdge` set it up with, and `panel.New`
  takes `Firewall.TrustedEdge` and the edge's ranges from
  `Options.Visitors`, refusing a trusted edge the factory does not read
  behind. The System page warns when the ranges it lists are not those
  the factory trusts.
- The panel's order and switches are in force: `pipeline.Catalog` (PHP
  `PipelineCatalog`, with the Laravel provider's pipeline and
  `StageFactory`) is every stage the firewall can run, the app's
  (`pipeline.Builtin`, `pipeline.Instance`, `pipeline.Lazy`, built only
  while switched on; `Overrides` for a built-in stage built the app's
  way), the built-in ones they leave out and the components built in the
  panel, with the stored `pipeline.order`, `pipeline.enabled` and
  `pipeline.disabled` over them. Its `Pipeline()`
  (`inspection.NewResolvedPipeline`) reads the settings and the
  components switched on for each request and builds the stages again
  only when they changed, so a stage switched off or on, a new order or a
  component switched on in the panel is in force from the next request
  on, in every process sharing the database, with no restart. Shieldon's
  own stages are built from the settings in force and the stores.
  `setup.Config.Firewall` (`FirewallConfig`: the stages, by default
  `pipeline.DefaultStages()`, the PHP package's, and what the built-in
  stages need) makes `Shieldon.Catalog`; `Shieldon.Firewall()` runs it,
  with the bans the honeypot and the probes ask for
  (`rules.RequestedBans`), `Shieldon.Challenges` resets its stages, and
  `PanelOptions` gives the panel the same catalog, whose dashboard,
  System page, Rule components page, order check, dry run and probe
  tester read it and build its stages as the firewall does
  (`panel.Firewall.Catalog`). The System page fails a stage the firewall
  cannot build (`pipeline.StageError`, `pipeline.MissingStoreError`) and
  warns when the firewall runs a pipeline built in code
  (`panel.Firewall.Pipeline`), which the switches do not reach. The
  panel and the firewall share one set of stores: the stores given in
  `setup.Config.Panel.Firewall` replace the configured ones, `setup.Build`
  refuses another catalog or any pipeline for the panel (the app's own
  stages go in `Config.Firewall.Stages`), and `panel.New` reads the
  settings through its `Catalog`'s loader (its defaults and schema),
  refusing a `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults`
  or `Firewall.Schema` other than its `Catalog`'s (`Catalog.Loader`,
  `Catalog.Rules`), and a catalog's pipeline without its catalog. `pipeline.Config.TrustedBotLimits`
  (`setup.FirewallConfig.TrustedBotLimits`) sets the trusted crawlers'
  lookups and memory.
- `settings.Loader` (the settings in force, read from the store on every
  load; `Store`, `Defaults`, `Schema`; a nil schema is
  `settings.DefaultSchema()`) and `settings.Nest`.
- Admin panel, the Edge firewalls and Rule components pages, read only:
  a provider's connection test, each provider's blocklist (held, waiting
  and kept-off bans, as the next sync would change them), the edge
  networks' ranges with a search and an address check
  (`panel.Firewall.EdgeRanges`), the inspection pipeline with the
  components built in the panel, the order judge's findings for an order
  being edited, a dry run of a sample request through the stages checked
  in memory, and the scanner probes with their tester. The dashboard and
  the System page read the pipeline with its stored order and components.
- `storage.InMemoryComponentRepository`, the components built in the
  panel, in memory.
- Admin panel, preview (package `panel`, see `PANEL.md`): the PHP
  package's React frontend, copied into `panel/frontend` from the PHP
  commit in `contracts/panel/UPSTREAM`, built into `panel/dist` and
  compiled in with `go:embed`, so users never need Node; the panel
  contract copied verbatim into `contracts/panel`. `panel.New` returns an
  `http.Handler` for the panel's path (`/shieldon` by default) that serves
  the login page, the dashboard and every other page as the HTML shell
  with its bootstrap, the built files under `/static/` (hashed files
  cached for good), and the uploaded logo (none until the settings API
  lands), with the contract's headers and its guest redirects.
- Panel accounts of the port's own: `panel.AccountStore` with memory and
  JSON file stores, the PHP rules (usernames, 12 to 256 character
  passwords, display names), and server-side sessions behind an opaque
  cookie id that the store sees only as a keyed hash.
- `auth.PasswordHasher`: PBKDF2-HMAC-SHA256 in the PHC string the three
  ports share (`$pbkdf2-sha256$i=600000$...`), 16-byte salts, constant-time
  checks, the count read from each hash and `NeedsRehash` below the
  current one.
- `cmd/shieldon`, the command line: `shieldon admin create`, `password`,
  `reset-2fa` and `list` over the panel's account file, with passwords
  read without echo (`stty`, turned back on at Ctrl-C) on a terminal, or
  as one line of a piped standard input; `panel.AdminCommand` runs the
  same over any store.
- `scripts/panel-diff.sh`: what changed in the PHP repository's panel and
  contract (and the REST API document the frontend test reads) since
  `UPSTREAM`, and where this port's copies differ, are missing or add
  files.
- CI builds the frontend, runs its lint, type check and 100% coverage
  tests, and fails when the build differs from the committed `panel/dist`.
- Panel sign-in and account API, as the contract describes it: the
  session (`GET /api/auth/session`), signing in with a password and then
  a TOTP code or a single-use recovery code, signing out, sudo mode
  (`POST /api/auth/confirm`, 15 minutes, 423 elsewhere), and the Account
  page's operations (the account, the password, two-factor setup,
  turning it off, new recovery codes). The CSRF token per session (419),
  the session id renewed at sign-in, sudo mode and a password change, a
  changed password ending the account's other sessions, the contract's
  sign-in throttle and route limits (429 with `Retry-After` and
  `X-RateLimit-*`), and an older password hash replaced at sign-in. The
  operations are a table checked both ways against `openapi.json`.
- TOTP secrets sealed with AES-256-GCM under a key derived from the
  panel's `SecretKey`; `panel.NewCacheSessionStore` (sessions in any
  `contracts.Cache`), `Options.Counters` (the throttle in any
  `contracts.CounterStore`), `Options.Visitors` (the client's address
  behind trusted proxies, as the middleware reads it) and `Options.Audit`
  (the sign-in and account events, for the audit log of a later stage).
- Panel accounts and sessions in the app's SQL database, shared by every
  server: `panel.SQLAccountStore` and `panel.SQLSessionStore` over a
  `sqlstore.Database` (MySQL/MariaDB, PostgreSQL, SQLite; the app's own
  `*sql.DB` and driver), with `panel.SQLSchema` creating
  `shieldon_panel_users` and `shieldon_panel_sessions`, shieldon.js's
  tables statement for statement (the PHP package's `shieldon_users`
  columns, under the ports' name). The Python port's `panel_users` has
  the same columns (and an index on `role`), but its `panel_sessions`
  has another shape (`payload`, no `account_id` or `last_seen_at`): a
  database shared with a Python app gives the panel another prefix.
  Usernames unique through the table's index (two servers creating one
  store it once, in an app's transaction too, under a savepoint), TOTP
  steps and recovery codes spent by one conditional `UPDATE`, sessions
  keyed by the keyed hash of their id and swept at most once a minute
  through the index on `expires_at`, after the save and best effort (a
  sweep that fails fails no request). Both run the stores' contract suites and the contract's
  cases; `scripts/sql-databases.sh` runs them on real MySQL and
  PostgreSQL. `shieldon admin` stays on the account file (a DSN needs a
  driver the module does not take): an app runs `panel.AdminCommand`
  over `SQLAccountStore` from a program that links its driver.
- Panel pages that read the firewall, as the contract describes them:
  `getDashboard`, `listRules`, `getRule`, `listLogs`, `listAudit`,
  `listUsers`, `getSettings`, `getEdge`, `getSystem` and
  `runNetworkChecks`, over the stores of the new `panel.Options.Firewall`
  (`panel.Firewall`: the rules, log, settings and edge state, the settings
  schema and defaults, the box sealing stored credentials, the app's
  inspection pipeline and the System page's `panel.Environment`), with
  Laravel's query validation messages, each ban's place at the edge per
  driver, and credentials never shown or quoted.
- The audit log: `panel.AuditStore` (`Record`, `Query`, `Count`,
  `Prune`) with `panel.MemoryAuditStore` (its newest
  `panel.DefaultMemoryAuditEntries`, 10000, or
  `panel.NewLimitedMemoryAuditStore(n)`'s) and `panel.SQLAuditStore` (the
  `shieldon_panel_audit` table, created by `panel.SQLSchema` and
  `shieldon migrate`); `panel.Options.Audit` now takes an `AuditStore`, in
  memory when nil, and `setup` keeps it in the SQL database for the SQL
  drivers.
- `setup`'s `PanelOptions` fills each empty field of the app's
  `panel.Environment` and runs the app's own health checks after the
  configuration's.
- `scripts/panel-screenshots.sh` takes every page served by default.
- The System page in Go's terms: the Go version and platform, the
  `SHIELDON_*` environment variables (`setup.ConfigFromEnv`), where the
  counters, rules, logs and settings are kept, and the health checks of
  PHP's `shieldon:doctor` that apply here (the database, each store, the
  settings, stored credentials, the pipeline order, the CAPTCHA driver,
  each edge firewall with optional network checks, the last syncs, an
  Owner able to sign in). The frontend's words naming PHP or Laravel on
  these pages are reworded for Go in all 15 languages
  (`panel/frontend/src/i18n/port.ts`, listed in `PANEL.md`).
- The contract's cases replayed: 193 of 397 (memory and SQL stores), and
  the screenshots of every page served (Login, Account, Dashboard, Rules,
  Logs, Audit, Users, Settings, Edge firewalls, the blocklist, the ranges
  and Rule components) match the baselines with 0 differing pixels
  outside the contract's allow-list (the System page is allow-listed
  whole).
- `sqlstore.NewSchemaOf`, `sqlstore.TableDef`, `sqlstore.IndexDef` and
  `Schema.Types` (`sqlstore.ColumnTypes`): a package's own tables beside
  the SQL stores', created, listed and dropped as theirs are.
- The contract's 76 cases of these operations replayed against the panel
  on the seed and held to `openapi.json`, and `scripts/panel-screenshots.sh`,
  which takes the Login and Account screenshots of the panel on the seed
  and compares them with the contract's baselines.
- Choosing the storage from configuration (package `setup`, README
  "Choosing the storage"), as the PHP package's `config/shieldon.php`:
  `database` (`driver` `memory`, `sqlite`, `mysql`, `pgsql` or the
  Go-only `file`, a directory needing no SQL driver; `path`, `prefix`,
  and the app's `*sql.DB` as `connection`, required for every SQL
  driver) holds the rules, logs, settings, edge state and the panel's
  accounts, two-factor policy and by default its sessions and the
  counters; `counters` and `panel.sessions` (`database`, `cache` with the
  app's `contracts.Cache`, or `memory`) and the panel's options.
  `setup.LoadConfig` (JSON, snake_case keys), `setup.ConfigFromEnv` and
  `Config.WithEnv` (`SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`,
  `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`,
  `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`,
  `SHIELDON_PANEL_SECRET_KEY`, `SHIELDON_PANEL_SESSION_MINUTES`; a key the
  configuration sets wins over its variable, the variable over the
  default); `setup.Build` checks it, refusing with a `*setup.ConfigError`
  that names the key, and returns the stores, `Migrate` (every table,
  idempotent), the Firewall with temporary bans, the challenge action and
  the panel's options and panel over them. Building the stores by hand
  stays the advanced path. The `file` driver keeps the panel's accounts
  and policy in JSON files and the counters and sessions in a file
  cache; the firewall's rules, logs, settings and edge state stay in
  memory with it (`shieldon migrate` says so). `memory` suits tests,
  `file` and `sqlite` one server, `mysql` and `pgsql` several.
- `shieldon migrate`, and `shieldon admin` over the configured accounts:
  both read `--config <file.json>` with the `SHIELDON_*` variables
  (`--accounts` and `SHIELDON_PANEL_ACCOUNTS` still name an account file).
  `setup.Command` is the same command line as a library, for an app's own
  program that links its SQL driver and gives the connection.
- The panel's two-factor policy kept where the accounts are:
  `panel.SQLTwoFactorPolicy` in the new `panel_files` table (shieldon.js's
  `PanelSqlSchema` statement for statement; the row
  `panel.two-factor-policy`, as the PHP package's `shieldon_files`), and
  `panel.FileTwoFactorPolicy`, a JSON file. `panel.SQLTables` lists the
  panel's tables.
- `enums.DatabaseDriver` and `enums.StoreDriver`.

### Changed

- The panel's copy is of the PHP repository's `f5b4092` (contract 1.3.0,
  `contracts/panel/UPSTREAM`). Every frontend word the contract now lists
  as speaking of the PHP package (`php artisan` and `shieldon:` commands,
  `config/shieldon.php`, `.env`, Laravel and its TrustProxies, gate and
  cached routes, `laravel/mcp`, a Blade component, a PHP class) is worded
  for Go in all 15 languages (`panel/frontend/src/i18n/port.ts`, listed
  in `PANEL.md`): the app's configuration and code, its `SHIELDON_*`
  variables, `shieldon migrate`, and for the MCP server and the REST API
  "not available in this port yet". The Settings, Edge firewalls, Edge
  ranges, Rule components and System pages name no PHP or Laravel any
  more.
- The built-in stages' descriptions (`Describe()`, `getPipeline`'s
  `PipelineStage.description`, now `x-shieldon-ecosystem` in the
  contract) are this port's: the stored rules are made on the Rules page
  or by the app's code (not `shieldon:ban`), the honeypot's traps by
  `honeypot.TrapGenerator` (not `shieldon:honeypot generate`), the
  JavaScript cookie needs `CookieFilter.Script` in each page (not
  `<x-shieldon::cookie-script />`), and the sessions filter the
  middleware's `SessionID` option. The case replay compares a built-in
  or app stage's description as any string, a component's as recorded.
- `panel.SQLSchema` now has a third table, `panel_files` (the two-factor
  policy's row): an app that already calls `SQLSchema(d).Create` gets it
  on its next `Create`, `Statements()` lists its statement, and `Drop`
  now removes it too.
- `panel.AdminCommand` (and so `setup.Command` and `shieldon admin`)
  finds a terminal on `Stdin` by itself: an `*os.File` that is one, with
  neither `Interactive` nor `Echo` set, asks for the password twice with
  the echo off, so an app's own command never shows it. Ctrl-C while the
  echo is off turns it back on and then goes on to the process as it
  would have (the stock command no longer exits with 130 itself).
- `shieldon admin` refuses `SHIELDON_PANEL_ACCOUNTS` beside
  `SHIELDON_DB_DRIVER` (the two name different accounts) instead of
  choosing the account file; `--accounts` or `--config` says which.

## [1.0.0]

The first release of the port: everything of Shieldon 3.x Core, with
`net/http` middleware in front of it. Not tagged yet.

### Added

- Quality gates before any feature code: `scripts/check.sh` runs gofmt,
  go vet, staticcheck, the architecture test and `go test -race`, and fails
  below 100.0% statement coverage. CI runs it on Go 1.24, 1.26 and 1.27.
- `TestArch*` architecture rules (stdlib-only dependencies, contracts are
  interfaces, leaf packages, no debugging leftovers or `os.Exit`, justified
  panics and coverage markers), each proven against fixtures in
  `testdata/arch`.
- `PORTING.md`: conventions, stage plan and a per-file checklist for the port
  of Shieldon 3.x Core.
- Foundations (stage 1): the enums (`enums`), the dependency-free contracts
  (`contracts`), clocks and whole-second timestamps (`clock`), IP addresses,
  ranges, sets and hostnames (`ipnet`), the system and cached DNS resolvers
  with forward confirmation (`dns`), an event dispatcher (`dispatch`), the
  permission matrix and role presets (`access`), TOTP, base32 and recovery
  codes (`auth`), custom logo checks (`branding`), the first events
  (`events`) and shared test fakes (`internal/fakes`).
- Detection (stage 2): `httpx.VisitorFactory` (client address through
  trusted proxies and forwarding headers) with the shipped edge ranges of
  Cloudflare, AWS CloudFront, Google and Azure Front Door; `inspection`
  (`Visitor`, `Verdict`, stage descriptions and the inspection pipeline
  contract); the rules of `inspection/checks` (IP, header, user agent, rDNS,
  trusted bot, probe, honeypot, rule list, tripwire) and the filters of
  `inspection/filters` (frequency, cookie, referer, multi-session, session
  limit); stored rules and bans in `rules` (`RequestedBans`,
  `TemporaryBans`); the probe catalogue (`probes`); honeypot traps, trap
  files and the trap generator (`honeypot`); and the in-memory counter store
  and rule repository of `storage`.
- Architecture rules: the stage 2 packages' dependency direction is fixed,
  and every exported type with an `Inspect` method in `inspection/checks`
  and `inspection/filters` asserts that it is an `inspection.Stage`.
- Architecture rule: enum-like types (a string or integer type with
  constants) live only in package `enums`.
- Components, pipeline and firewall (stage 3): components built in the panel
  from conditions (`components`: `Condition`, `Component`, `Stage`, the
  `Repository` contract); the pipeline layout over the configuration with
  its stored order and switches, the built-in stages, the order judge and
  the dry run (`pipeline`); `shieldon.Firewall`, which stores temporary and
  requested bans and dispatches `events.IPBanned`, `events.BanEscalated` and
  `events.VisitorBlocked`.
- Architecture rule: `components.Stage` asserts that it is an
  `inspection.Stage`, as the stages of `inspection/checks` and
  `inspection/filters` do.
- Storage, logs and queries (stage 4): the in-memory counter store, rule,
  log, settings and edge state repositories (`storage`), with the pool
  arithmetic and settings encoding a store of one's own needs; the SQL
  stores for MySQL, PostgreSQL and SQLite with PHP's schema and statements
  (`storage/sqlstore`; bring your own `database/sql` driver, for SQLite
  too); a counter store over any `contracts.Cache` (`storage/cachestore`)
  and a file-backed cache (`storage/filecache`); log entries, queries and
  the log repository contract (`logs`); the dashboard's figures
  (`queries`); the edge values and `edge.StateRepository` the edge state
  stores name (`edge`); and the shared store suites every store passes
  (`internal/storetest`). Log entries, log queries and rules refuse an
  unknown action, reason or rule type, and every repository refuses a zero
  entry or rule.
- Architecture rules: the stage 4 packages' dependency direction is fixed
  (`storage`, `storage/sqlstore`, `storage/cachestore`,
  `storage/filecache`, `logs`, `queries`, `edge`, `internal/paging`,
  `internal/storeerr`, `internal/edgestate`, `internal/storetest`); CI
  installs `sqlite3` for the SQL store tests.
- CAPTCHAs (stage 5, `captcha`): the self-hosted image CAPTCHA (drawn with
  the standard library in GD's bitmap font), slider puzzle (drawn or cut
  from the site's JPEG, PNG or GIF pictures, with a miss limit per client
  and an optional on-disk cache of scaled backgrounds) and proof-of-work
  check, Google reCAPTCHA v2 and v3, Cloudflare Turnstile, and
  `HTTPFormPoster` for the providers' siteverify calls. Tokens are signed
  with HMAC-SHA256 and spent once in the shared counter store; randomness
  comes from `crypto/rand` and answers are compared in constant time. The
  browser scripts and the slider's stylesheet ship embedded, verbatim from
  PHP.
- Alerts (stage 6, `alerts`): ban alerts to Slack and Discord webhooks and
  a Telegram bot (`SendBanAlerts`, `DeferredAlerts`), worded in English or
  your own messages with plural rules (`Composer`), held back to one alert
  per kind and window plus a summary on the shared counter store
  (`Throttle`), and posted through any `contracts.HTTPClient`
  (`HTTPWebhookPoster`; by default an `*http.Client` with a short timeout
  that follows no redirects). Webhook URLs and bot tokens stay out of
  errors, logs and encodings (`Secret`); failures go to a report function
  or an injected `*slog.Logger` (`slog.Default()` when nil), never into the
  request. Alerts ignore the request context's cancellation, so a client
  that hangs up after tripping a ban does not silence its alert, and
  `DeferredAlerts` keeps each request's events apart (`Begin`).
- Architecture rule: `captcha` imports only `contracts`, `inspection`,
  `internal/phpstr` and `ipnet`.
- Edge firewalls (stage 7, `edge`): `Sync` makes each provider's list hold
  the site's permanent bans and nothing else (reconciliation in batches,
  duplicates removed first, a dry run, one `SyncResult` per provider that
  never fails the run); `DesiredBlocklist` reads the bans, capped at
  `max_entries`, and `Safety` keeps the reserved ranges, your own ranges
  and trusted bots off the edge. Drivers: a Cloudflare IP list (Lists API,
  bulk operations polled), AWS WAF IP sets (WAFV2, signed by the module's
  own SigV4 signer, `AWSSigV4`), Google Cloud Armor address groups (a
  service account's JWT signed RS256 with `crypto/rsa`) and an Azure WAF
  policy's custom rules (Front Door or Application Gateway, client
  credentials, ETag-guarded writes). `FromSettings` and `Build` build the
  drivers from settings and report, without quoting a secret, the ones
  that cannot be built. `HTTPSender` sends over any
  `contracts.HTTPClient`; by default an `*http.Client` with a 10 s timeout
  that follows no redirects, reading at most `MaxBody` bytes. Failures are
  `*SyncFailedError` and `*InvalidSettingError`, safe to log (`Describe`).
- The secret holder, the truncation and the safe naming of errors moved
  from `alerts` to `internal/vault`, `internal/textlimit` and
  `internal/errname`, shared by `alerts` and `edge` (`alerts.Secret` is
  now an alias of `vault.Secret`).
- Renamed `enums.AwsWafScope` to `enums.AWSWAFScope` and
  `enums.AzureWafPolicyType` to `enums.AzureWAFPolicyType` (Go
  initialisms, as the rest of the API).
- Architecture rule: `edge` imports neither `alerts` nor `events`.
- Run-time settings (`settings`): the schema of the settings an admin
  panel may change (`DefaultSchema`, `With` for an app's own), each typed
  and bounded (`Setting`), and the settings in force, the static
  configuration with the stored ones layered over it (`Resolve`).
  Credentials are stored sealed by a `SecretBox`; `AESGCMBox` seals with
  AES-256-GCM under a key of yours.
- Actions (`actions`): `BanIP`, `UnbanIP`, `AllowIP`, `RevokeAllow`,
  `ResetCounters`, `ResolveChallenge`, `PruneExpired`, `UpdateSettings`,
  `ArrangePipeline`, `KeepOffEdge` and `SyncEdge`, each dispatching its
  event (`events.IPAllowed`, `IPUnbanned`, `AllowRevoked`,
  `CaptchaPassed`, `EdgeSynced`, ...).
- `net/http` middleware (`middleware.New`): inspects every request, shows
  the block page (403, or 503 for a queue, with `Retry-After` when the
  verdict gives one) or the challenge page with the CAPTCHA, resolves
  posted answers through `middleware.ChallengeResolver` and sends the
  visitor back once solved, and sends deferred ban alerts after the
  handler, once the response is flushed (`DeferredAlerts.Pending`). Works with Gin, Echo, Chi and the rest through their standard
  adapters (`docs/guide/frameworks.md`).
- Documentation in `docs/`: the middleware, wiring by hand, how it works,
  CAPTCHA drivers, honeypot, scanner probes, alerts, edge firewalls,
  run-time settings and storage.
- Architecture rules: `settings` and `actions` have a fixed dependency
  direction, `events` may name the sync results through the leaf
  `edge/edgeresult` (where `edge.Entry` and `edge.SyncResult` now live,
  re-exported under their old names), no library package imports
  `middleware`, and the CAPTCHA test double lives apart
  (`internal/fakes/fakecaptcha`) since `captcha`'s own tests import
  `internal/fakes`.
- `scripts/check.sh` writes the coverage profile to a temporary file
  (`KEEP_COVERAGE=1` keeps it in `coverage.out`), so two runs at once
  do not overwrite each other's.
- The SQL stores run on real MySQL 8.4 and PostgreSQL 17 servers in CI
  (job `sql-engines`): `integration/` is a module of its own holding the
  drivers, so the library's `go.mod` still requires nothing.
- Every library package has an entry in the architecture test's
  dependency-direction map; a new package without one fails the gate.
- URLs are read as PHP's `parse_url()` reads them (`internal/phpurl`, a
  port of `php_url_parse_ex2()`), for the request path, the AWS signature
  and the alerts' redaction: a malformed absolute-form target such as
  `http:///p` gives the path `/`, as in PHP.
- `filecache.Cache.Prune` also deletes what a process that died mid-write
  or mid-removal left behind, once a minute old.
- `captcha.NewHTTPFormPoster(nil)` builds a client with a 5-second timeout
  that follows no redirects, as the alerts' and edge drivers' do.
- The slider CAPTCHA holds one scaled picture per background file and
  size, the latest version's, so replacing backgrounds on a running server
  does not grow memory.
- Naming before the first tag: the proof-of-work constants are
  `ProofOfWork*` (were `Pow*`), and the edge request interface and its
  implementation are `edge.Sender` and `edge.HTTPSender` (were `edge.HTTP`
  and `edge.ClientHTTP`).
