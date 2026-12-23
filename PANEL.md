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

The copy is of PHP commit `0d0cfba`
(`0d0cfbad049031757a50f4523029a0bd8bc31710`).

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

The frontend's own words that name PHP or Laravel (contract README, "The
frontend's own words") are unchanged; none is on the login or account
pages, and a later stage settles them.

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
visitor factory, the audit hook, the logo, the hasher, the nonce and the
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

The client's address (the throttle, the last sign-in, the audit hook) is
the remote address, or with `Options.Visitors` the client behind the
trusted proxies, read as the middleware reads it (give both the same
`httpx.VisitorFactory`).

`Options.Audit` (`panel.AuditLog`) gets the events PHP's audit log
records here: `session.login` (with the second factor used, and the
recovery codes left after one), `session.login_failed`,
`session.two_factor_failed`, `session.confirm`, `session.confirm_failed`,
`session.logout`, `account.password`, `account.two_factor_enabled`,
`account.two_factor_setup_failed`, `account.two_factor_disabled` and
`account.recovery_codes`, with the actor, the address and the
`User-Agent`. The audit log's store and page (`listAudit`) are a later
stage; until then an app may keep the entries itself.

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
log yet (the audit store comes with the audit API).

## The contract's cases

`panel/contract_test.go` replays every case of `contracts/panel/cases`
whose every step is an operation of the table: 76 of 397, the Login and
Account page cases among them. Each runs on a freshly loaded seed (the
accounts with their passwords hashed, their TOTP secrets sealed and
their recovery codes hashed; the two-factor policy) with the clock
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

The 321 others need operations of later stages. The test fails when a
case of an operation served here is skipped, but for these four, each of
which also calls a later stage's operation: `confirmPassword.json`
(`createUser`), `disableTwoFactor--required.json`
(`updateTwoFactorPolicy`), `logout.json` (`getDashboard`) and
`verifyTwoFactor--recovery-code.json` (`listAudit`); the page cases of
the other pages wait for their pages' API.

The same cases run again over the SQL stores (`SQLAccountStore` and
`SQLSessionStore` on SQLite), and the stores themselves (with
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
scripts/panel-screenshots.sh                  # Login (desktop and phone) and Account
scripts/panel-screenshots.sh Login,Account    # the pages, by pages.json's names
FUZZY=1 scripts/panel-screenshots.sh          # with a Chromium other than browser.json's
```

starts the panel on the seed (`TestFixtureServer` in
`panel/fixture_server_test.go`, a test that serves only when
`SHIELDON_PANEL_FIXTURE` names an address, on `127.0.0.1`, until it is
stopped: the seed loaded as in the replay, the clock frozen at `now`,
CSRF checks on), takes the screenshots with the contract's harness
(`--base-url`), and compares them with `contracts/panel/screenshots`. The
screenshots, and a diff image of each that differs, are in `shots/port`
(ignored by git). In Chromium 159.0.8154.112 (`browser.json`'s), Login,
Login--mobile and Account match the baselines with 0 differing pixels.

The harness checks the sign-in it makes from the newest entry of `GET
/api/audit`, which the audit log's stage serves. Until then the fixture
server answers that one request itself, from the entries the panel gave
its `Options.Audit` hook (so the check still reads the address and
`User-Agent` the panel recorded); it is a test, nothing of it is in the
package.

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
over, write the new full hash to both `UPSTREAM` files, rebuild, and
replay the cases.
