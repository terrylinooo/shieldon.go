# The admin panel in Go

The admin panel of Shieldon 3.x is a React frontend and a server that
answers it, as the panel contract (`contracts/panel`, copied from the PHP
repository) describes. This port serves the same contract from package
`panel`, with the PHP package's frontend copied unchanged but for the
differences listed below. [PORTING.md](PORTING.md) covers the Core.

## Layout

| Path | What it is | Copied from the PHP repository |
| --- | --- | --- |
| `contracts/panel/` | The contract: `openapi.json`, the README, the seed, the cases, the screenshots | `contracts/panel/`, verbatim; `UPSTREAM` added, as the contract asks |
| `contracts/panel/UPSTREAM` | The full hash of the PHP commit everything here was copied from | |
| `panel/frontend/` | The frontend's source, tests and configuration (`package.json`, its lock file, Vite, TypeScript, ESLint) | `resources/panel/`, as committed (no `node_modules/`, no `coverage/`) |
| `panel/frontend/UPSTREAM` | The same hash, beside the frontend | |
| `panel/frontend/go.mod` | Keeps the folder out of the Go module (below) | no |
| `panel/dist/` | The build, committed, compiled into the package with `go:embed` | no: built here |
| `scripts/panel-screenshots.mjs` | The screenshot harness | `scripts/panel-screenshots.mjs`, verbatim |
| `scripts/panel-diff.sh` | What changed upstream since `UPSTREAM` | no |

The copy is of PHP commit `f5b4092`
(`f5b4092c1134787b85e3508926be2bb9fd1ebd5c`).

## Building the frontend

Node is a development and CI tool only: the build is committed in
`panel/dist` and compiled into the package, so a program that imports
`panel` never needs Node, and the files cannot go missing (the PHP shell's
"publish the files" alert has no counterpart).

```sh
cd panel/frontend
npm ci
npm run lint
npm run typecheck
npm run coverage   # fails below 100% statements, branches, functions, lines
npm run build      # writes ../dist; commit it
```

CI (`.github/workflows/ci.yml`, job "Admin panel frontend") runs the same
and fails when the fresh build differs from the committed `panel/dist`.
The build is reproducible: at `UPSTREAM` it gives the same hashed file
names as the PHP package's `public/`. Build inside the git checkout, or
delete `coverage/` before `npm run build`: outside a checkout no
`.gitignore` keeps Tailwind from scanning the coverage report's HTML,
and the stylesheet's hash changes (CI deletes it before its build, so the
check does not lean on the root `.gitignore`).

`panel/frontend/go.mod` makes the folder a module of its own, so `go vet
./...` and `go test ./...` do not descend into `node_modules/`, where npm
packages may ship `.go` files (`flatted` does); `scripts/check.sh` keeps
`node_modules/` out of gofmt for the same reason.

The panel reads Vite's `manifest.json` as PHP's `PanelAssets` does: the
entry `src/main.tsx` gives the script and its stylesheets, and the favicons
(`favicon.svg`, `favicon-32.png`, `apple-touch-icon.png`) sit beside it.
`panel.New` fails (`ErrAssets`) when the build lacks any of them.

## Differences from the PHP frontend

Every file of `panel/frontend` is the PHP repository's at `UPSTREAM` but
these (`scripts/panel-diff.sh` lists them):

| File | Change | Why |
| --- | --- | --- |
| `vite.config.ts` | `build.outDir` is `../dist` (and its comment says so), not `../../public` | the build must be inside package `panel` for `go:embed` |
| `test/apidocs.test.tsx` | reads the REST API document from `test/fixtures/rest-openapi.json` instead of `../../docs/3.x/openapi.json` | the test's fixture is the PHP repository's REST API document, which has no place in this repository's docs; the fixture is that file at `UPSTREAM`, unchanged |
| `test/challenge-form.test.ts`, `test/proof-of-work.test.ts`, `test/slider.test.ts`, `test/honeypot-plugin.test.ts` and `test/fixtures/{honeypot,proof-of-work-form.html,slider-form.html}` | left out | they test code the PHP package ships outside the panel (the CAPTCHA drivers' scripts in `src/Core/Captcha/scripts` and the honeypot's Vite plugin in `resources/vite`), at paths this repository does not have; the port's CAPTCHA scripts are `captcha/assets` |
| `test/fixtures/rest-openapi.json` | added | above |
| `go.mod`, `UPSTREAM` | added | above |
| `src/i18n/port.ts` | added | this port's own words (below), every key in all 15 languages |
| `src/i18n/index.tsx` | `DICTIONARIES` is `withPort({...})` | merges `port.ts` over the copied dictionaries, which stay unchanged |
| `test/apidocs.test.tsx`, `test/apikeys.test.tsx`, `test/components.test.tsx`, `test/edge.test.tsx`, `test/edgepage.test.tsx`, `test/logo.test.tsx`, `test/system.test.tsx` | the English words they look for are `port.ts`'s | they find the reworded messages |
| `test/port-words.test.ts` | added | holds `port.ts` to the contract: every key of the README's list in every language, in force over the copied dictionaries, and none naming PHP, Laravel, artisan, `config/shieldon.php`, `.env`, `laravel/mcp` and the like, so an update that brings a new such word fails until it is worded here |

### The frontend's own words

The frontend's own words that speak of the PHP package (contract
README, "The frontend's own words": its full list of keys, with the page
that shows each) are worded for Go, every key of that list in all 15
languages, in `src/i18n/port.ts`. The contract asks a port to word them
in its copy of the locale files; this port keeps them in one module
merged over the copied dictionaries instead, so that the locale files stay
the PHP repository's byte for byte and `scripts/panel-diff.sh` shows an
update's changes to them without this port's mixed in. The
screenshots allow these words where a baseline shows them
(`Settings.png`, `Edge.png`, `EdgeRanges.png`, `Components.png`; the
System page whole), so the pages match their baselines with 0 differing
pixels outside those regions. The keys:

| Key | PHP says | This port says |
| --- | --- | --- |
| `edge.unreadable` | run `php artisan migrate` | run `shieldon migrate` |
| `edgePage.intro`, `settings.intro`, `components.stored` | a value saved here replaces (goes over) the one in `config/shieldon.php` (and `.env`) | the one in the app's configuration |
| `edgePage.proxyNone` | Laravel's TrustProxies decides the client IP | the address the request comes from, or the one behind the proxies `trusted_proxies.proxies` lists |
| `edgePage.proxyHint` | set in `config/shieldon.php` (`shieldon.trusted_proxies.preset`, `SHIELDON_TRUSTED_PROXY_PRESET`) | set in the app's configuration (`trusted_proxies.preset`, `SHIELDON_TRUSTED_PROXY_PRESET`) |
| `ranges.intro` | kept in the database every server reads | read from the ranges Shieldon ships or those the app refreshes into the folder `trusted_proxies.ranges_dir` names (`httpx.WriteEdgeRanges`) |
| `secret.hintConfig` | comes from `.env` or `config/shieldon.php` | comes from the app's configuration |
| `logo.configured` | set in `config/shieldon.php` | set in the app's configuration |
| `system.intro` | without opening `.env` or running artisan | without opening the configuration or running a command |
| `system.healthIntro`, `system.healthNetworkIntro` | the checks of `php artisan shieldon:doctor` (`--edge`) | the panel's health checks (with the network checks) |
| `system.envVar` | `.env:` | `Environment variable:` |
| `system.configCached`, `system.routesCached` | cached configuration and routes, `php artisan config:cache` and `route:cache` | the configuration is read, and the routes set, when the app starts: a change takes effect after a restart |
| `system.storageIntro` | the counters in a cache store, `php artisan cache:clear` | where the app's configuration keeps them; starting the counters over lifts no ban |
| `system.storage.custom` | the app's own class, bound in Laravel's container | the app's own store, given in place of Shieldon's |
| `system.storage.settings.what` | over `config/shieldon.php` | over the app's configuration |
| `system.storage.hint.per_request` | PHP-FPM, `shieldon.counters.cache_store`, `CACHE_STORE` | `counters.driver` (`SHIELDON_COUNTERS_DRIVER`) `database`, `cache` over a shared Redis, or `memory` on one server |
| `system.storage.hint.undefined` | not defined in `config/cache.php` or `config/database.php` | not given in the app's configuration (`database.driver`, `counters.driver`) |
| `system.storage.hint.sqlite` | an sqlite file on this server | an sqlite file, or this process's memory (the `memory` and `file` drivers) |
| `system.storage.hint.single_server`, `system.storage.hint.cacheSqlite` | use the cache stores `redis`, `memcached` or `database` (Laravel's) | `counters.driver` `database` on MySQL or PostgreSQL, or `cache` over a Redis every server shares |
| `system.state.auth_mode.gate` | the `viewShieldon` gate | the app's own check |
| `system.state.not_routed`, `mcp.status.not_routed`, `apiDocs.status.not_routed` | not in Laravel's cached routes | not mounted |
| `system.row.php`, `system.row.laravel`, `system.row.environment`, `system.row.config_cached`, `system.row.routes_cached` | PHP, Laravel, Laravel's environment, configuration and route caches | Runtime, Framework, App environment, Configuration read at startup, Routes set at startup (rows this port does not send) |
| `system.row.go`, `system.row.platform`, `system.row.secret_key`, `system.row.secure_cookie`, `system.row.database` | (none: PHP's rows are PHP, Laravel) | the labels of the System page's Go rows |
| `blocklist.keepBanNote` | kept in the database; a later change to `config/shieldon.php` | saved with the stored settings (whichever store `database.driver` gives); a later change to the app's configuration |
| `ranges.manualList` | refresh it with `php artisan shieldon:edge-ranges azure --file` | download it into the folder the app reads its ranges from (`httpx.LoadEdgeRanges`) |
| `components.how.config`, `components.fromConfig`, `components.resetConfirm`, `components.resetDone` | `config/shieldon.php` gives (gives again) the order and the switches | the app's configuration does |
| `probes.intro` | `config/shieldon.php` replaces the groups (`probes.catalogue`) or adds to them (`probes.extra`) | the app's configuration replaces them or adds to them (`setup.FirewallConfig.ProbeGroups`, or `pipeline.Config.ProbeGroups` when the catalog is built by hand) |
| `stage.rule_list.description` | the bans of the Rules page, the API and `shieldon:ban`; one database lookup | of the Rules page and of the app's own code; one rule store lookup (as `RuleListRule.Describe` says) |
| `stage.honeypot.description` | traps made by `php artisan shieldon:honeypot generate` | made by `honeypot.TrapGenerator` |
| `stage.header.description` | `shieldon.rules.header.deny` (`config/shieldon.php`) | the deny list the app gives in code (`setup.FirewallConfig.HeaderDeny`) |
| `stage.cookie.description` | `<x-shieldon::cookie-script />` in the layout | the script of `CookieFilter.Script` in every page it protects |
| `stage.multi_session.description` | the session middleware before Shieldon's | the middleware's `SessionID` option, with the app's session middleware before Shieldon's |
| `help.edge.sync_on_change` | the scheduled `shieldon:edge-sync` | needs `Panel.EdgeSyncOnChange` on the app's event dispatcher; otherwise only the app's scheduled sync (`Panel.SyncEdge`) |
| `help.edge.skip_trusted_bots` | crawlers `TrustedBotRule` verified | crawlers the Trusted crawlers stage verified (the catalog's `trusted_bots` stage, unless the app gives `Firewall.TrustedBots`) |
| `help.edge.providers.google.credentials` | a key file's path only in `config/shieldon.php` | only in the app's configuration |
| `mcp.disabledHint`, `mcp.notInstalledHint`, `mcp.notRoutedHint`, `apiDocs.mcp.noSchemas` | `shieldon.mcp.enabled`, `laravel/mcp`, `php artisan route:cache`, `illuminate/json-schema` | the MCP server is not available in this port yet |
| `mcp.install`, `system.row.mcp_package` | `laravel/mcp` | not available in this port yet; MCP support (not available in this port yet) |
| `system.hint.restNotRouted`, `apiDocs.disabledHint`, `apiDocs.notRoutedHint` | `php artisan route:cache`, `shieldon.api.enabled` (`SHIELDON_API_ENABLED`) | the REST API is not available in this port yet |
| `apiDocs.mcp.limit.never_block` | `shieldon.edge.never_block` | the `edge.never_block` setting |

The API keys and API docs pages are a later phase: their keys are worded
"not available in this port yet" until the MCP server and the REST API
land, and are worded again then.

Three texts the components write themselves, not through a key, still
name the PHP package; the contract leaves them to a later stage, and
this port shows them unchanged (its frontend copy changes no
component):

- `php artisan shieldon:admin create`, on the login page while no Owner
  exists. This port's command is `shieldon admin create` (see "The
  admin command"); once an Owner exists the login page never shows it.
- `composer require laravel/mcp`, on the API keys page when
  `McpInfo.status` is `not_installed`, which this port never answers.
- `config/shieldon.php` in the System page's "Every variable ... reads",
  when `SystemInfo.config_file` is null. `setup` answers
  `setup.ConfigFromEnv` (`setup.ConfigSource`); an app that builds
  `panel.Options` by hand sets `Firewall.Environment.ConfigFile` to name
  its own.

The built-in stages' own descriptions (`Describe()`, answered as
`PipelineStage.description`, which the contract marks
`x-shieldon-ecosystem`) are this port's too, in the same words (below,
"The Rule components page"); the frontend shows its translation of a
built-in stage's (`stage.{id}.description`), and the server's for an
app's stage.

## Serving

`panel.New(panel.Options{...})` returns a `*panel.Panel`, an
`http.Handler` for everything under the panel's path (`/shieldon` by
default; mount it at `Path()` and `Path() + "/"`):

| Route | Operation | What |
| --- | --- | --- |
| `GET /login` | `getLoginPage` | the shell, open to all: Shieldon's own logo for a guest, the custom one for someone signed in (as PHP's `ShellController`) |
| `GET /`, `GET /{page...}` | `getShellHome`, `getShellPage` | the shell; a guest is redirected to `/login` (302), or gets 401 JSON when it asks for JSON. `{page}` is held to the contract's pattern; anything else is 404 |
| `GET /logo` | `getLogo` | the uploaded logo, signed in only; 404 while there is none |
| `GET /static/{file}` | (none: PHP serves them from `public/vendor/shieldon`) | the built files; those under `assets/` (hashed names) are cached for a year, `immutable`, the favicons for an hour, each with an `ETag` |
| `/api/auth/...`, `/api/account...` | the sign-in and account operations | below ("Signing in and the account") |
| `GET /api/dashboard`, `/api/rules`, `/api/rules/{ip}`, `/api/logs`, `/api/audit`, `/api/users`, `/api/settings`, `/api/edge`, `/api/system`, `POST /api/system/network-checks` | `getDashboard`, `listRules`, `getRule`, `listLogs`, `listAudit`, `listUsers`, `getSettings`, `getEdge`, `getSystem`, `runNetworkChecks` | below ("The firewall's pages") |
| `POST /api/edge/test/{provider}`, `GET /api/edge/blocklist/{provider}`, `/api/edge/ranges`, `/api/edge/ranges/{edge}`, `/api/edge/ranges/{edge}/check` | `testEdgeProvider`, `getEdgeBlocklist`, `listEdgeRanges`, `getEdgeRanges`, `checkEdgeRange` | below ("The edge firewalls' pages") |
| `GET /api/components`, `POST /api/components/pipeline/check`, `POST /api/components/trial`, `GET /api/components/probes`, `POST /api/components/probes/test` | `getPipeline`, `checkPipeline`, `trialPipeline`, `getProbes`, `testProbe` | below ("The Rule components page") |
| `/api/...` (the others) | | 404 until their stage lands |

Every route is an entry of the operations table (`panel/operations.go`):
the operation id, method and path, `x-shieldon-auth`, the permissions,
sudo mode and the route limit, as `openapi.json` gives them (a test holds
each entry to the document, and counts the document's operations not
served yet). A request is checked in the order PHP's routes declare
their middleware (`AuthorizePanel`, `RequirePermission` and
`RequireConfirmation` come before `ThrottleRequests`): the route (404, or
405 with `Allow`), the CSRF token of a request that is not `GET` or
`HEAD` (419), the sign-in (401 JSON, or a 302 to the login page; 403
`two_factor_setup` for a `signed_in` operation), each permission (403
`forbidden` with the one missing), sudo mode (423), then the route limit
(429). A request turned away before the route limit is not counted and
carries no `X-RateLimit-*` headers, so guests cannot use up a signed-in
user's bucket for the same address. Then comes the operation's
handler, whose answer is written after the session is saved. A later stage adds an operation as one entry and its handler: a
path's parameters are in braces (`/api/rules/{ip}`), each taking one
segment or the expression the entry's `Where` gives it (as Laravel's
`where()`; getShellPage's `{page}` is held to the frontend's pages), and
reach the handler through `call.param`. Every JSON answer carries
`Cache-Control: no-store, private` (they hold the CSRF token, TOTP
secrets and recovery codes; the cases do not compare it on JSON).
`HEAD` is answered as `GET`. Every answer carries
`X-Frame-Options: DENY` and `Content-Security-Policy: frame-ancestors
'none'` (added beside any policy of the app's). The shell is
`resources/views/panel.blade.php` in `html/template`: the locale as a
language tag and its direction (PHP's `TextDirection`), the favicons, the
stylesheets and the module script with the CSP nonce (`Options.Nonce`),
the "Loading" and `<noscript>` notes in the PHP package's 15 languages,
and the bootstrap (`ShellBootstrap`) as JSON, with `Cache-Control:
no-store, private` and `X-Robots-Tag: noindex, nofollow`.

The contract's runtime fields (`x-shieldon-ecosystem`) take this port's
values: `ShellBootstrap.appName` is `Options.AppName` (`Shieldon` when
blank) and the session cookie is `Options.CookieName`
(`shieldon_session`). The others come with the operations that answer
them.

## Accounts, passwords and sessions

### Where they are kept: the configuration

Package `setup` builds the panel's stores from the same configuration as
the firewall's (README, "Choosing the storage"), as the PHP package's
`database.connection` holds its `users` and `files` tables:

| `database.driver` | Accounts | Two-factor policy | Sessions (`panel.sessions.driver` `database`, the default) |
| --- | --- | --- | --- |
| `sqlite`, `mysql`, `pgsql` (the app's `*sql.DB`) | `SQLAccountStore` | `SQLTwoFactorPolicy` | `SQLSessionStore` |
| `file` (a directory) | `FileAccountStore` (`panel-accounts.json`) | `FileTwoFactorPolicy` (`panel-two-factor-policy.json`) | `NewCacheSessionStore` over `storage/filecache` (`cache/`) |
| `memory` | `MemoryAccountStore` | `MemoryTwoFactorPolicy` | `MemorySessionStore` (the default with `memory`) |

`memory` is for tests and demos; `file` and `sqlite` are one server's
(each server would have accounts and sessions of its own); several
servers keep the accounts in `mysql` or `pgsql` and the sessions beside
them or in a shared Redis (`cache`), as README's "Choosing the storage"
table says. A row of the two-factor policy is read as shieldon.js reads
it: the known roles of its JSON list, anything else in the list left
out.

`panel.sessions.driver` `cache` keeps the sessions in the app's
`contracts.Cache` (`panel.sessions.cache`, a Redis adapter), `memory` in
the process; the sign-in throttle and route limits count in the
configured counters (`counters.driver`). The panel's options are the
`panel` section (`path`, `secret_key`, `session_minutes`,
`secure_cookie`, `cookie_name`, `app_name`, `locale`, and in code the
visitor factory, the audit log's store, the firewall's pages (`panel.Firewall`), the logo, the hasher, the nonce and the
logger); `PanelOptions()` of what `setup.Build` returns gives
`panel.Options` over the configured stores, `Panel()` the panel itself,
and `Migrate` creates the panel's tables with the firewall's. Without
`panel.secret_key` (or `SHIELDON_PANEL_SECRET_KEY`) there is no panel,
and both say so, naming the key. The stores below stay the advanced
path: give `panel.Options` any of them by hand.

### The stores

`panel.AccountStore` keeps the panel's accounts:

| Store | Where | When |
| --- | --- | --- |
| `MemoryAccountStore` | memory | tests; accounts that need not outlive the process |
| `FileAccountStore` | one JSON file (mode 0600, written through a temporary file renamed over it) with the fields of PHP's `shieldon_users` table | one server; `shieldon admin` changes it directly |
| `SQLAccountStore` | the `panel_users` table of the app's SQL database (MySQL, MariaDB, PostgreSQL, SQLite) | several servers, or an app that keeps its data in its database |

`SQLAccountStore` and `SQLSessionStore` (below) take the
`sqlstore.Database` the firewall's SQL stores take: the app opens the
`*sql.DB` with the driver it imports (the module ships none), and names
the dialect and the table prefix (`shieldon_` by default) to
`sqlstore.NewDatabase`. `panel.SQLSchema(db).Create(ctx)` creates their
tables (and `SQLTwoFactorPolicy`'s) beside `sqlstore.NewSchema(db).Create(ctx)`'s, idempotently, so it
can run on each deploy:

```go
db, err := sql.Open("mysql", dsn) // the app's driver: go-sql-driver/mysql, pgx, modernc.org/sqlite...
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix)
err = panel.SQLSchema(d).Create(ctx)
p, err := panel.New(panel.Options{
	SecretKey: key,
	Accounts:  panel.NewSQLAccountStore(d),
	Sessions:  panel.NewSQLSessionStore(d, nil),
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
})
```

The three tables are shieldon.js's (`PanelSqlSchema`, statement for
statement: the same names, columns, types and indexes), so
`shieldon_panel_users`, `shieldon_panel_sessions` and
`shieldon_panel_files` by default. `panel_files` holds small named
documents, as the PHP package's `shieldon_files` (`name` its primary key,
`type`, `content`, `updated_at`): the two-factor policy is its row
`panel.two-factor-policy`, `application/json`, the roles' values as a
JSON list, as PHP and shieldon.js write it. The Python port differs:

- Its `panel_users` has the same columns, and one more index (on
  `role`): the two ports share the table whichever creates it.
- Its `panel_sessions` has another shape (`id`, `payload`, `expires_at`;
  no `account_id`, `data` or `last_seen_at`). Each port creates the table
  `IF NOT EXISTS` under the same name, so in a database a Python app
  shares, whichever creates it first breaks the other's session store
  (an unknown column on each save, or `SQLSchema(db).Create` failing on
  the index on `account_id`). Give this panel's `sqlstore.Database`
  another prefix there, or keep its sessions in a cache.
- Its `SqlAccountStore` spends a recovery code only while the stored list
  is the text `json.dumps` writes (`["a", "b"]`, with spaces); this port
  and shieldon.js write compact JSON (`["a","b"]`), so a Python server
  cannot spend a recovery code this port wrote. This port spends codes
  whichever wrote them.

Even where the sessions' table is the same (shieldon.js), a session of
one port is never another's: the rows' keys (this port: HMAC-SHA256 of
the id under `SecretKey`; shieldon.js: SHA-256) and their `data` differ,
so a port finds no session in another's rows, and a user signed in on a
Go server signs in again on a Node one. The ports share the accounts
only.

The accounts' columns are those of the PHP package's `shieldon_users`
(the Laravel migration's), under another name on purpose: PHP keeps
Laravel password hashes and secrets sealed with `APP_KEY` there, which no
port reads, so in a database a PHP app shares a Go app neither reads nor
writes the other's accounts. The ports share the password hashes (below);
a TOTP secret is sealed under each panel's own `SecretKey`, so an account
moved to another port signs in with its password and sets two-factor
authentication up again (`reset-2fa`). Times are Unix seconds; the
permissions and the recovery codes' hashes are JSON lists. The username
is unique through the table's unique index, so two servers creating one
name at once store it once (the second gets "This username is taken"); a
TOTP step is used and a recovery code spent by one conditional `UPDATE`
each, so two requests at once cannot both use one code. Over a
`sqlstore.Database` of `WithTx` (a transaction of the app's), an account
is inserted under a savepoint, so a name the unique index refuses is
still "This username is taken" on PostgreSQL, which would abort the
transaction otherwise.

`panel.Accounts` holds PHP's rules: a username of 2 to 64 letters,
digits, `.`, `_`, `@` or `-`, starting with a letter or a digit, unique in
any case and stored in lower case; a password of 12 to 256 characters; a
display name of at most 100 (the username when blank).

Passwords are PBKDF2-HMAC-SHA256 (`auth.PasswordHasher`) in the PHC
string the three ports share,
`$pbkdf2-sha256$i=<iterations>$<salt>$<key>` (standard base64 without
padding, a 16-byte salt from `crypto/rand`, a 32-byte key), 600000
iterations by default, checked in constant time with the count read from
the stored hash, so older hashes keep working; `NeedsRehash` tells the
sign-in to hash again below the current count. PHP uses
Laravel's hasher instead. The shared test vector is in
`auth/password_test.go`. TOTP (RFC 6238, SHA-1, 30 seconds, 6 digits,
base32 secrets) and the recovery codes (ten, `abcde-fghjk`, single use,
kept as SHA-256) are Core's `auth` package, with the RFC test vectors.

Sessions are kept on the server (`panel.SessionStore`):

| Store | Where | When |
| --- | --- | --- |
| `MemorySessionStore` (the default) | memory | one server; a restart signs everyone out |
| `NewCacheSessionStore` | any `contracts.Cache` (`storage/filecache`, or a shared Redis adapter of the app's) | outlives a restart; shared when the cache is |
| `SQLSessionStore` | the `panel_sessions` table, beside the SQL accounts | several servers sharing the app's database |

Each drops an expired session when it is loaded and sweeps the expired
ones at most once a minute (`SQLSessionStore`: one `DELETE ... WHERE
expires_at <= ?` through the index on `expires_at`, by each server, after
the save; a sweep that fails, say a lock wait against another server's
writes, fails no request, and the next save sweeps again; the cache's own
expiry for the cache store), so a flood of cookieless
requests, each saving a guest's session, costs no scan of every session
per request. `MemorySessionStore` has no size cap, so such a flood grows
its memory until the sessions expire, after `SessionLifetime`: a panel
reachable from the internet is better given the cache or the SQL store.
A `panel_sessions` row is the keyed hash of the session's id (its
`id`, never the id itself), the session as JSON (`data`: the CSRF token,
the account and its password's fingerprint, the sudo and second-factor
times), the account signed in (`account_id`, NULL for a guest), when it
was saved last and when it expires, in whole seconds.

Several servers behind a load balancer need both kinds shared: the
accounts in `SQLAccountStore` (a `FileAccountStore` on each server's
disk would differ), and the sessions in `SQLSessionStore` or
`NewCacheSessionStore` over a shared cache, or a signed-in request that
reaches another server finds no session there. Give them the same
`SecretKey`, and share the throttle's counters too (`Options.Counters`).

The cookie
(`shieldon_session`, HttpOnly, SameSite=Lax, `Secure` with
`Options.CookieSecure`, path the panel's) holds only a random 32-byte id;
the store sees it only as an HMAC-SHA256 under a key derived from
`Options.SecretKey`, so a copy of the store opens no session. Each
session has its own CSRF token. A sign-in lasts `Options.SessionLifetime`
(30 minutes) without a request, and ends when the account's password
changes (the session keeps a fingerprint of the hash, as PHP's does) or
the account is gone.

`Options.TwoFactorPolicy` is the roles two-factor authentication is
required of (none by default; the seed's is Admin), kept in memory
(`MemoryTwoFactorPolicy`, the default), a JSON file
(`FileTwoFactorPolicy`) or the `panel_files` table
(`SQLTwoFactorPolicy`, shared by every server); a role a store does not
know is left out, and a damaged SQL row reads as no role: such an account
without it gets the pages, where the frontend shows the setup, and 403
`two_factor_setup` from what answers JSON.

The logo store (`Options.Logo`, `panel.LogoStore`) is read-only in this
stage: without one the panel shows Shieldon's own logo and `GET /logo`
answers 404. Uploading and removing it come with the settings API.

## Signing in and the account

The operations of `x-shieldon-auth` `guest` and `setup`, and the
account's own (PHP `AuthController`, `AccountController`, `PanelAuth`,
`TwoFactor`, `LoginThrottle`):

| Operation | What |
| --- | --- |
| `getSession` | who is signed in, the state (`guest`, `two_factor`, `two_factor_setup`, `signed_in`), the permissions, `setup_required` while no Owner exists, `session_minutes`, the CSRF token |
| `login` | the password; a wrong username and a wrong password get the same 422 after the same work (an unknown username is checked against a dummy hash made once at the hasher's current count, never a stored account's). With two-factor authentication on, the state is `two_factor` for 5 minutes, on a new session id |
| `verifyTwoFactor` | a TOTP code (each step once: the store's `UseTOTPStep` is atomic) or a recovery code (used up: `SwapRecoveryCodes`); 401 `expired` after 5 minutes or without the password first |
| `logout` | a new session id and a new CSRF token; a guest may sign out too |
| `confirmPassword` | sudo mode for 15 minutes, with the password or a code, on a new session id; signing in counts |
| `getAccount` | the account and its second factor: on, required by the policy, recovery codes left |
| `changePassword` | the current password, then the new one (12 to 256 characters, repeated); the session stays, on a new id, and the account's other sessions end |
| `beginTwoFactor`, `confirmTwoFactor` | a new secret and its `otpauth://` URI (issuer `Shieldon`, or `Shieldon (AppName)`), in force once a code from the app matches; then ten recovery codes, shown once |
| `regenerateRecoveryCodes`, `disableTwoFactor` | new codes; off (refused while the policy requires it of the role) |

Signing in renews the session id, and so do sudo mode and a password
change (the contract asks it of the sign-in and the password; this port
does it at sudo mode too). An older password hash (fewer iterations than
the hasher's) is replaced at a sign-in. Messages are Laravel's
validation texts, in this port's words (the contract compares only the
keys of `errors`).

TOTP secrets are stored sealed (AES-256-GCM, a key derived from
`Options.SecretKey`, a random nonce each), as PHP seals them with
`APP_KEY`; a secret that cannot be opened (another key) passes neither a
code nor a recovery code, as in PHP, and `shieldon admin reset-2fa` turns
the account's second factor off. Recovery codes are stored as SHA-256
hashes. No secret, code or password is logged or written to the audit
hook.

The sign-in throttle is the contract's ("Rate limits"): 5 wrong
passwords a minute per username and address, 20 per address; 5 wrong
codes (or passwords given again for sudo mode or a new password) a minute
per account and address, 15 in 15 minutes per account; and the route
limits of `x-shieldon-throttle` (`confirmPassword` 20 a minute,
`changePassword` 10), with `X-RateLimit-Limit` and `X-RateLimit-Remaining`
on their answers. The counters are in `Options.Counters`, any
`contracts.CounterStore` (an in-memory one by default; give several
servers the firewall's shared store). Unlike Laravel's `RateLimiter`,
whose window starts at the first failure, a window here is fixed to the
clock (its start is in the counter's key, as `CounterStore` asks):
`Retry-After` is the time left in it. The limits are the same, but for a
burst at a window's edge: at worst twice a limit gets through around an
edge (10 wrong passwords for one username in about two seconds, 40 from
one address, 10 wrong codes per account and address, 30 per account
across the 15-minute window's edge), and never more, since each window
counts on its own. A sliding count would need the previous window's
count weighted by time, which changes `Retry-After` and the counts the
cases record, so it is left for a later, contract-wide change.

The client's address (the throttle, the last sign-in, the audit log) is
the remote address, or with `Options.Visitors` the client behind the
trusted proxies, read as the middleware reads it (give both the same
`httpx.VisitorFactory`).

`Options.Audit` (`panel.AuditStore`, in memory when nil) keeps the events PHP's audit log
records here: `session.login` (with the second factor used, and the
recovery codes left after one), `session.login_failed`,
`session.two_factor_failed`, `session.confirm`, `session.confirm_failed`,
`session.logout`, `account.password`, `account.two_factor_enabled`,
`account.two_factor_setup_failed`, `account.two_factor_disabled` and
`account.recovery_codes`, with the actor, the address and the
`User-Agent`; `listAudit` reads them ("The audit log" below).

## The admin command

The first Owner is created only on the command line, never from the web
(the contract has no setup flow):

```sh
shieldon admin create <username> [--name <name>] [--role owner|admin|operator|viewer] [--password-stdin] [--config <file.json> | --accounts <file>]
shieldon admin password <username> [--password-stdin] [--config <file.json> | --accounts <file>]
shieldon admin reset-2fa <username> [--config <file.json> | --accounts <file>]
shieldon admin list [--config <file.json> | --accounts <file>]
shieldon migrate [--config <file.json>]
```

The accounts are where the configuration keeps them: `--config` (a JSON
file, `setup.LoadConfig`) with the `SHIELDON_*` variables beneath it
(`SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, ...), the same the app reads.
`--accounts <file>`, or `$SHIELDON_PANEL_ACCOUNTS` when neither flag is
given, is an account file instead (`FileAccountStore`), as before
(`$SHIELDON_PANEL_ACCOUNTS` beside `$SHIELDON_DB_DRIVER` is refused: the
two name different accounts, and the app's panel reads the second's);
`shieldon migrate` creates the tables (or the `file` driver's directory).
Flags may come before or after the task. A password is asked for twice with the terminal's echo
off (`stty -echo`, run with the terminal as its standard input; the
standard library cannot turn echo off itself, and `golang.org/x/term` is a
dependency); Ctrl-C or SIGTERM while the echo is off turns it back on
before the command exits. When standard input is not a terminal (a pipe,
a file), the password is its first line, without a prompt or a second
copy, and `--password-stdin` always reads it so:

```sh
printf '%s\n' "$PASSWORD" | shieldon admin create alice --accounts accounts.json
```

Where `stty` is missing or fails (Windows), the command refuses to read a
password that would show and asks for `--password-stdin`.

`shieldon` opens the `file` and `memory` drivers only (it refuses
`memory` for `admin`: the accounts would vanish with the process).
Opening a SQL database needs a driver, and the module takes no
dependencies, so the command cannot take a DSN: a driver it does not link
in cannot be named by a flag. An app whose accounts are in SQL runs
`setup.Command` from a small program of its own (or a subcommand of its
binary), which links the app's driver and gives its configuration with
the connection: the same `migrate` and `admin` tasks and flags, over the
same stores the app builds.

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: db}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

(`--config` and `--accounts` are refused there: the app gives the
configuration, and no variable is read but through the app's
`WithEnv`, so the command works on the tables the server does.) `panel.AdminCommand` alone runs the account tasks over
any `AccountStore`:

```go
func main() {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	d, err := sqlstore.NewDatabase(db, enums.DialectPostgreSQL, sqlstore.DefaultPrefix)
	if err != nil {
		log.Fatal(err)
	}
	cmd := &panel.AdminCommand{
		Accounts: panel.NewSQLAccountStore(d),
		Name:     "myapp admin",
		Stdin:    os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
	}
	os.Exit(cmd.Run(context.Background(), os.Args[1:]))
}
```

(When `Stdin` is a terminal, an `*os.File` such as `os.Stdin` at a
prompt, and neither `Interactive` nor `Echo` is set, the command asks for
the password twice with the echo off, as `shieldon admin` does; piped in,
or read through any other `io.Reader`, it is one line of standard input.)

Against PHP's `shieldon:admin`: `delete` waits for the API keys (an
account's keys go with it), and the changes are not written to the audit
log yet (they come with the user operations' stage).

## The firewall's pages

The pages that read the firewall (`panel/firewall_api.go`,
`panel/system.go`) read the stores of `Options.Firewall`
(`panel.Firewall`): `Rules`, `Logs`, `Settings`, `EdgeState` (each in
memory when nil), the settings `Schema` and `Defaults` (the PHP package's
`config/shieldon.php` defaults, `panel.DefaultSettings`), the
`SettingsSecrets` box (AES-256-GCM under a key derived from the panel's
`SecretKey` when nil), the `Catalog` of the stages the firewall runs,
`TrustedEdge`, `TrustedBots`, `EdgeHTTP` (the System page's network
checks) and the `Environment` the System page describes. `setup.Build`
fills the stores, the `Catalog` (`setup.Shieldon.Catalog`, the one
`Shieldon.Firewall` runs) and each empty field of the `Environment` from
the configuration ("Choosing the storage" in the README; an app's own
`Environment.Checks` run after the configuration's). The app gives the
rest, which only it knows: `Disabled`, `LogsDisabled`, `CaptchaDrivers`
and `EdgeHTTP`; or, for a firewall over a pipeline built in code, that
`Pipeline` instead of a `Catalog` (below). `TrustedEdge` and the edge's
ranges come from the visitor factory (`Options.Visitors`, below), and
`TrustedBots` from the trusted crawlers stage the catalog runs, unless
the app gives its own.
Each answer is
PHP's controller's:

| Operation | What it reads |
| --- | --- |
| `getDashboard` | `queries.Dashboard`: the counts, the last day's chart, the newest log entries, the stages in force (the Core's names for the built-in ones: `IpRule`..., an app's own by its type's name, `component:<id>`); the page's edge card is `getEdge`'s |
| `listRules`, `getRule` | the rules, filtered, paged and with each ban's place at the edge (synced, partial, pending, excluded, and why, per driver), as PHP's `EdgeStatus` |
| `listLogs` | the firewall log, filtered by address, action, reason and time, as Laravel validates the query (422 with its messages) |
| `listAudit` | the audit log (below) |
| `listUsers` | the accounts, the role presets, the permission matrix and the two-factor policy |
| `getSettings` | every setting of the panel's schema with its value, default and choices; the edge credentials only with `edge_credentials:view`, never their values |
| `getEdge` | the edge drivers, their problems (no credentials, a driver unknown, a credential that no longer opens), the sync records |
| `getSystem`, `runNetworkChecks` | the install (Go, the platform, the panel), the features, the environment variables, where each kind of data is kept, and the health checks (below) |

A store that fails is a 500 and a line in the panel's log, but for the
edge state of the rules list, which leaves the edge column out. A
credential is never shown, logged or quoted in a problem: errors from an
edge provider go through `edge.Describe`.

### The edge firewalls' pages

`panel/edge_api.go`, as PHP's `EdgeController::test`,
`EdgeBlocklistController` (with `EdgeBlocklistView`) and
`EdgeRangesController`, read only:

| Operation | What |
| --- | --- |
| `testEdgeProvider` | builds the provider from the settings in force (switched on or not) and asks it for its list, through `Firewall.EdgeHTTP`: `{ok, provider, held}`, or `{ok: false, provider, message}` with the problem (`edge.Describe`, never a credential); 10 a minute |
| `getEdgeBlocklist` | a page of what a provider switched on held after its last sync (each entry kept, or removed by the next sync and why: kept off, past the cap, no ban any more), the bans waiting for it, or those kept off it, with the counts; the bans are read in the sync's order (manual first) up to `edge.max_entries`, so the work is bounded by the cap, and the provider itself is never asked; 404 for a provider that is off. `sync_queued` is always false: this port has no queue, a sync runs when asked |
| `listEdgeRanges`, `getEdgeRanges`, `checkEdgeRange` | each edge network's ranges (`Firewall.EdgeRanges`: by default those Shieldon ships, `httpx.ShippedEdgeRanges`, and for the visitor factory's edge the ranges it trusts; with `trusted_proxies.ranges_dir`, setup gives `httpx.LoadEdgeRanges` over that folder), counted, paged and searched, and whether an address is inside them |

One source says where the client's address is read: the visitor
factory. `httpx.ForEdge` remembers its edge and ranges
(`VisitorFactory.Edge`, `EdgeRanges`), and `panel.New` takes
`Firewall.TrustedEdge` (the Edge firewalls page's "Trusted proxy
preset", the System page's row) and the edge's ranges from
`Options.Visitors`; a `TrustedEdge` the factory does not read behind is
refused. With setup, `trusted_proxies` (`preset`,
`SHIELDON_TRUSTED_PROXY_PRESET`; `proxies`; `ranges_dir`) builds that
factory once, `Shieldon.Visitors`, which the panel has already and the
app gives the middleware (`middleware.Options.Visitors`); setup refuses
`Panel.Visitors` beside `trusted_proxies`, and a `TrustedEdge` other than
the preset. The System page warns when the ranges the page lists for the
edge are not those the factory trusts (refreshed since it was built:
restart).

The exclusions are the same for the page and the sync: `edge.never_block`,
the allow list and, while `edge.skip_trusted_bots` is on, the crawlers
the firewall's trusted crawlers stage verified (`Firewall.TrustedBots`
when the app gives one, otherwise the `IsVerified` of the `trusted_bots`
stage the catalog runs; none while that stage is switched off).
`Panel.SyncEdge(ctx, events)` runs the sync as the settings in force set
it up (the drivers of `edge.drivers` with the credentials stored here,
`edge.max_entries`, `edge.dry_run`, those exclusions) and records each
provider's result in `Firewall.EdgeState`, which the pages read: run it
from the app's scheduled job. `Panel.EdgeSyncOnChange(delay)` is the
listener behind `edge.sync_on_change` (PHP's `QueueEdgeSync`): registered
on the app's event dispatcher (`dispatch.On(onChange.Handle)`, the
dispatcher the actions and the firewall get), it runs `SyncEdge` in the
background `delay` (default 10 s, PHP's `shieldon.edge.delay`) after a
permanent ban, an unban, an allow, an escalation, expired rules pruned or
an edge or allow-list setting changed, one run waiting at a time; with
the setting off, no edge firewall switched on, or the listener not
registered, only the scheduled sync pushes the bans. This port has no
queue: each process syncs after its own changes, and `Wait` lets the
runs started finish at shutdown.

The Rules page is read-only in this port for now (its writes come with
the panel's write stage), so the rules `stage.rule_list.description`
speaks of are, until then, those the app's own code makes
(`actions.BanIP`, the stages' bans).

### The Rule components page

`panel/pipeline_api.go` and `panel/stages.go`, as PHP's
`ComponentController` (index, check, trial), `ProbeController` (index,
test) and `PipelineChanges`, read only, over the one catalog of the
stages, `pipeline.Catalog` (PHP's `PipelineCatalog` and
`PipelineLayout`, with `StageFactory` for the built-in stages): the
app's stages (`setup.Config.Firewall.Stages`, `pipeline.DefaultStages()`
by default) in their order and switched on, every built-in stage they
leave out, switched off, the components built in the panel
(`Catalog.Components()`, in memory until the stage that edits them
brings a store of its own), switched off, and the order and switches
stored in the settings (`pipeline.order`, `pipeline.enabled`,
`pipeline.disabled`) over them.

The firewall runs the same catalog (`Catalog.Pipeline()`, which
`setup.Shieldon.Firewall` builds on): for each request it reads the
settings in force (no cache: the settings table is read every time, so a
change stored by any process sharing the database is in force at its
next request) and the components switched on, and builds the stages
switched on again only when either changed (a stamp of every setting and
of those components); a stage switched off is never built. So switching a
stage off or on, reordering, or switching a component on in the panel
changes what the next request meets, with no restart (the page's own
saving, `arrangePipeline`, comes with the panel's changes;
`actions.ArrangePipeline` stores a layout as it will, and the
acceptance tests in `setup/pipeline_in_force_test.go` store through it). The dashboard's
stages (`Catalog.Running`), the System page's pipeline checks, the page,
its order check and its dry run (`Catalog.Builder`, the firewall's own
builders) all read it.

A firewall over a pipeline built in code (`shieldon.NewFirewall` over
`inspection.NewInspectionPipeline`) runs as built: given it as
`panel.Firewall.Pipeline` (and no `Catalog`), the pages show its stages
as the configured ones, the dry run runs them, and the System page warns
that the stored order and switches do not apply to it.
`panel.New` refuses a catalog's pipeline as `Firewall.Pipeline` (give its
`Catalog`), and a `Firewall.Settings` or `Firewall.Rules` other than the
stores the `Catalog` reads (`Catalog.Loader().Store()`,
`Catalog.Rules()`), which it takes when they are nil; the pages read the
settings through the catalog's own `settings.Loader`, with its defaults
and schema, so `panel.New` also refuses a `Firewall.Defaults` or
`Firewall.Schema` other than the loader's. `setup` gives both one set of
stores: `Config.Panel.Firewall`'s, when given, replace the configured
ones, and a `Panel.Firewall.Catalog` or any `Panel.Firewall.Pipeline` is
refused (`*setup.ConfigError`, key `panel.firewall`): the app's own
stages go in `Config.Firewall.Stages`.

What each request costs: a read of the settings store (uncached), one of
the components switched on when `pipeline.enabled` names any, and a
SHA-256 of the settings in force. The stages in force are read without a
lock; a new version is built once under the catalog's lock, the requests
meeting it waiting for that build, and the version built before is kept,
so a request that read the settings just before a change, or a change
undone, is built nothing again. The dry run calls the app's `Lazy`
factories for each trial, as the firewall would build the stages.

| Operation | What |
| --- | --- |
| `getPipeline` | every stage in order with its description, source, switch and settings; the components; what the order judge finds; how the order stands against the configuration; the components that no longer fit; the conditions' fields, methods and limits; and the version (a hash of the stored order and switches and of every component) |
| `checkPipeline` | the order judge's findings for an order being edited; 120 a minute |
| `trialPipeline` | runs a sample request through the stages checked in memory, nothing counted, stored or looked up, each built as the firewall builds it (`Catalog.Builder`): the components, the built-in stages from the settings in force and the catalog's `HeaderDeny`, `Traps`, `ProbeGroups`, `Routes` and `TrustedBots`, and the app's own stages from their `Spec` (an instance, or its factory); 60 a minute |
| `getProbes`, `testProbe` | the scanner probes' groups with their patterns and switches, the administrator's patterns and exceptions; what the probes stage makes of a path (the pattern, the exception, the app's route that answers it), with the catalogue the firewall's probes stage checks (`Catalog.ProbeCatalogue`); 60 tests a minute |

A stage's `description` is `x-shieldon-ecosystem` (contract 1.3.0): a
built-in stage's is its `Describe()`, the PHP package's English but for
what names PHP's runtime, which this port words for its own: the stored
rules come from the Rules page or the app's own code (PHP: "the API or
`shieldon:ban`"), the honeypot's traps are made by
`honeypot.TrapGenerator` (`shieldon:honeypot generate`), the JavaScript
cookie needs `CookieFilter.Script` in every page it protects
(`<x-shieldon::cookie-script />` in the layout), and the sessions filter
needs the middleware's `SessionID` option beside the session middleware
running first. An app stage's is the app's own; a component's is the
text stored with it.

### The audit log

`panel.AuditStore` (`Record`, `Query`, `Count`) keeps what the panel
records (the sign-in and account events now, every change later):
`panel.MemoryAuditStore` (the default) or `panel.SQLAuditStore`, the
`shieldon_panel_audit` table `panel.SQLSchema` creates beside the
accounts' (shieldon.js's columns, newest first by `created_at` then
`id`, the actor found by `LIKE` with its own `%`, `_` and `!` escaped).
`setup` keeps it in the SQL database for the SQL drivers, in memory for
`memory` and `file`. Each text is cut to its column's length before it
is recorded.

`MemoryAuditStore` keeps only the newest `panel.DefaultMemoryAuditEntries`
(10000) entries (`panel.NewLimitedMemoryAuditStore(n)` for another
limit): every failed sign-in is recorded, with up to 512 characters of
`User-Agent`, and the throttle limits them per address only, so without
the limit a flood from many addresses would grow the process's memory;
with it, the oldest entries go instead, and a flood can push the real
ones out. A panel reachable from the internet is better given
`SQLAuditStore` (a SQL `database.driver` in `setup`), which keeps every
entry until it is pruned. `Prune(ctx, before)` (PHP's
`AuditStore::prune`) deletes the entries recorded before a time, in
both stores (`SQLAuditStore`: one `DELETE ... WHERE created_at < ?`
through the index on `created_at`). PHP's `shieldon:prune` command and
its `shieldon.audit.retention_days` (365 days) are not in this port yet:
an app prunes on its own schedule, say
`store.Prune(ctx, time.Now().AddDate(0, 0, -365))` once a day on one
server. An actor type the SQL store does not know reads as a guest, as
in PHP. The actor filter folds case as each store can: the memory store
every letter (`strings.ToLower`), SQLite's `LOWER()` only ASCII ones (as
PHP's on SQLite), so a filter with other letters in another case can
match differently there.

The lists' time filters take what Laravel's `date` rule does after the
contract's pattern, the hour 24 and the second 60 rolled over as PHP's
`strtotime` has them (`2026-12-01T24:00` is the next day's midnight). A
filter given as an array (`page[]=1`) is refused on the same field, with
"must be a string" where Laravel says "must be an integer"; the cases
compare only the fields.

### The System page

The page is PHP's `SystemReport` with Go's rows: the Go version and the
platform instead of PHP and Laravel, `panel.Environment.Variables` (the
nine `SHIELDON_*` variables `setup.ConfigFromEnv` reads, the secret key
only "set") instead of `.env`, `ConfigFile` (`setup.ConfigFromEnv`), and
the storage of the counters, rules, logs and settings as the
configuration chooses them (single server for `memory`, `file` and
SQLite; shared for MySQL and PostgreSQL). The health checks are PHP's
`shieldon:doctor` checks that mean something here: the database answers
(`Environment.Checks`), each store reads, the settings are valid, the
stored credentials open, the stages the firewall runs build (a stage
that cannot, such as a filter switched on without the counters, fails
with its id and what it lacks), the pipeline's order and switches (stages
gone, `pipeline.Judge`'s findings; a warning when the firewall runs a
pipeline built in code, which they do not reach), the CAPTCHA driver, the
trusted proxy ranges (with a visitor factory behind an edge: a warning
when the ranges the Edge firewalls page lists are not those it trusts),
each edge firewall
(asked for its list by the network checks, at most 3 a minute), the
exclusions and the cap, dry run, the last syncs, and whether an Owner
can sign in.

## The contract's cases

`panel/contract_test.go` replays every case of `contracts/panel/cases`
whose every step is an operation of the table: 193 of 397, the Login,
Account, Dashboard, Rules, Logs, Audit log, Users, Settings, System, Edge
firewalls, edge blocklist, edge ranges and Rule components page cases
among them. Each runs on a freshly loaded seed (the
accounts with their passwords hashed, their TOTP secrets sealed and
their recovery codes hashed; the two-factor policy; the rules, the log,
the audit log, the settings with their credentials sealed, the
components, the pipeline's stored order and the edge's sync records and
Cloudflare list, a fake API answering the seed's token only and 403 to
any other, no request leaving the test) with the clock
frozen at the seed's `now` and moved only by a step's `advance`; the
actor signs in through the API (`GET /api/auth/session`, the password,
the TOTP code at the clock's time; 20 minutes before `now` without sudo
mode); requests come from the seed's client, carry the latest CSRF token
and the session's cookie, and fill `<capture:...>` and `<totp:...>`. Each
answer is compared as the README says (status; the listed headers with
their exceptions, `content-security-policy` as a sorted set of
policies; the body, the bootstrap or the bytes, with placeholders) and
checked against `openapi.json`: a documented status, and a body that
fits its schema (a checker of the contract's JSON Schema subset,
`panel/schema_test.go`).

Every field marked `x-shieldon-ecosystem` is recorded as `<ecosystem>`
and compared as anything, but `PipelineStage.description`, which the
cases record as the PHP package's wording: wherever an expected body
holds a pipeline stage whose `source` is not "panel" (the answers of
`getPipeline`, `arrangePipeline`, `resetPipeline` and the components'
operations, and the page cases' bootstraps), the replay takes its
description as any string (`ecosystemStages`), as the README's "What is
compared" says; a component's description is compared as recorded.

The 204 others need operations of later stages. The test fails when a
case of an operation served here is skipped, but for these two, each of
which also calls a later stage's operation: `confirmPassword.json`
(`createUser`) and `disableTwoFactor--required.json`
(`updateTwoFactorPolicy`); the page cases of the other pages wait for
their pages' API.

The same cases run again over the SQL stores (`SQLAccountStore`,
`SQLSessionStore`, `SQLAuditStore` and the firewall's `sqlstore`
repositories on SQLite), and the stores themselves (with
`SQLTwoFactorPolicy`) run the contract suites the memory, file and cache stores run (`panel/stores_test.go`),
on SQLite as the `sqlite` and the `pgsql` dialect (PostgreSQL's
placeholders and upserts are SQLite's too) through the test-only driver
over the `sqlite3` shell (`internal/sqltest`), with every driver call
failed in turn and MySQL's statements checked as text. With
`SHIELDON_TEST_MYSQL_DSN` and `SHIELDON_TEST_PGSQL_DSN` set,
`scripts/sql-databases.sh` runs them, the cases, and `setup`'s
configuration over the app's connection (`Build`, `Migrate` twice,
every store), on real MySQL and PostgreSQL: in a copy of the module that adds the two drivers, as the
module itself takes none.

```sh
SHIELDON_TEST_MYSQL_DSN='shieldon:shieldon@tcp(127.0.0.1:3306)/shieldon' \
SHIELDON_TEST_PGSQL_DSN='postgres://shieldon:shieldon@127.0.0.1:5432/shieldon' \
  scripts/sql-databases.sh
```

## Screenshots

```sh
scripts/panel-screenshots.sh                  # every page served: Login, Account, Dashboard, Rules, Logs, Audit, Users, Settings, System, Edge, EdgeBlocklist, EdgeRanges, Components (and the phone shots)
scripts/panel-screenshots.sh Login,Account    # the pages, by pages.json's names
FUZZY=1 scripts/panel-screenshots.sh          # with a Chromium other than browser.json's
```

starts the panel on the seed (`TestFixtureServer` in
`panel/fixture_server_test.go`, a test that serves only when
`SHIELDON_PANEL_FIXTURE` names an address, on `127.0.0.1`, until it is
stopped: the seed loaded as in the replay, the clock frozen at `now`,
CSRF checks on, and the System page given a fixed environment of the
`memory` driver), takes the screenshots with the contract's harness
(`--base-url`), and compares them with `contracts/panel/screenshots`. The
screenshots, and a diff image of each that differs, are in `shots/port`
(ignored by git). In Chromium 159.0.8154.112 (`browser.json`'s), Login,
Login--mobile, Account, Dashboard, Dashboard--mobile, Rules,
Rules--mobile, Logs, Audit, Users, Settings, Edge, EdgeBlocklist,
EdgeRanges and Components match the baselines with 0 differing pixels
outside the contract's allow-list, whose regions on Settings, Edge,
EdgeRanges and Components hold this port's wording of the frontend's
words about the PHP package (above); System is allow-listed whole (it
shows Go's rows, not PHP's) and is looked at instead. The harness checks the
sign-in it makes from the newest entry of `GET /api/audit`, which the
panel now serves.

## Updating from the PHP repository

```sh
scripts/panel-diff.sh ../shieldon HEAD          # the log and the diff since UPSTREAM
scripts/panel-diff.sh ../shieldon HEAD --stat   # the files only
```

shows what changed in `resources/panel`, `contracts/panel`, the harness,
the bundled edge range lists and `docs/3.x/openapi.json` (the source of
`test/fixtures/rest-openapi.json`) since `UPSTREAM`, then which files of
this port's copies differ from `UPSTREAM`'s, are missing or were added
(only those listed above may; an addition not listed is flagged "not in
PANEL.md").
To update: read `contracts/panel/CHANGELOG.md` from the version here up,
copy the three again from the new commit, carry the differences above
over, word any key the contract's "The frontend's own words" newly lists
in `src/i18n/port.ts` in every language (`test/port-words.test.ts` fails
until each is, or when a copied word that `port.ts` takes over brings
PHP's words back), write the new full hash to both `UPSTREAM` files,
rebuild, replay the cases and take the screenshots.
