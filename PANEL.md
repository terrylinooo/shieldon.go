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
and the stylesheet's hash changes.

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
| `/api/...` | | 404 until the API lands (stage P1b on) |

`HEAD` is answered as `GET`; another method is 405. Every answer carries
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

The panel's accounts are this port's own; none is shared with the PHP
package or another port. `panel.AccountStore` keeps them:
`MemoryAccountStore` (tests) and `FileAccountStore`, one JSON file (mode
0600, written through a temporary file renamed over it) with the fields
of PHP's `shieldon_users` table, which the server and the admin command
share. An app may keep them anywhere else (SQL) behind the interface.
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
sign-in (next stage) to hash again below the current count. PHP uses
Laravel's hasher instead. The shared test vector is in
`auth/password_test.go`. TOTP (RFC 6238, SHA-1, 30 seconds, 6 digits,
base32 secrets) and the recovery codes (ten, `abcde-fghjk`, single use,
kept as SHA-256) are Core's `auth` package, with the RFC test vectors.

Sessions are kept on the server (`panel.SessionStore`,
`MemorySessionStore` by default: a restart signs everyone out, and
several instances do not share them; it drops an expired session when it
is loaded and sweeps all of them at most once a minute, so a flood of
cookieless requests, each saving a guest's session, costs no scan of
every session per request). The
cookie (`shieldon_session`, HttpOnly, SameSite=Lax, `Secure` with
`Options.CookieSecure`, path the panel's) holds only a random 32-byte id;
the store sees it only as an HMAC-SHA256 keyed with `Options.SecretKey`,
so a copy of the store opens no session. Each session has its own CSRF
token. A sign-in lasts `Options.SessionLifetime` (30 minutes) without a
request, and ends when the account's password changes (the session keeps
a fingerprint of the hash, as PHP's does) or the account is gone. Sign-in
itself, the rotation of the id at sign-in and sudo mode, CSRF checks and
the sign-in throttle come with the API (stage P1b), and with them what
they need and this stage does not: trusted-proxy options that resolve the
client's address as Core does (the throttle's key, `last_login_ip`), a
`SessionStore` on the port's existing storage adapters (`cachestore`,
`sqlstore`) so sessions outlive a restart and are shared, and the sealing
of TOTP secrets with `Options.SecretKey` before any API writes one (until
then `TwoFactor.Secret` is stored as given). The routes will move to a
table of operations (operation id, auth state, permission, sudo,
throttle) checked against `openapi.json` both ways, as PHP's
`PanelContractTest` does.

`Options.TwoFactorPolicy` is the roles two-factor authentication is
required of (none by default; the seed's is Admin): such an account
without it gets the pages, where the frontend shows the setup, and 403
`two_factor_setup` from what answers JSON.

The logo store (`Options.Logo`, `panel.LogoStore`) is read-only in this
stage: without one the panel shows Shieldon's own logo and `GET /logo`
answers 404. Uploading and removing it come with the settings API.

## The admin command

The first Owner is created only on the command line, never from the web
(the contract has no setup flow):

```sh
shieldon admin create <username> [--name <name>] [--role owner|admin|operator|viewer] [--password-stdin] --accounts <file>
shieldon admin password <username> [--password-stdin] --accounts <file>
shieldon admin reset-2fa <username> --accounts <file>
shieldon admin list --accounts <file>
```

`--accounts` defaults to `$SHIELDON_PANEL_ACCOUNTS`; flags may come before
or after the task. A password is asked for twice with the terminal's echo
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
password that would show and asks for `--password-stdin`. A program that keeps its
accounts elsewhere runs `panel.AdminCommand` over its own store, with the
same tasks.

Against PHP's `shieldon:admin`: `delete` waits for the API keys (an
account's keys go with it), and the changes are not written to the audit
log yet (the audit store comes with the audit API).

## The contract's cases

`panel/contract_test.go` replays the cases of `contracts/panel/cases`
whose every step is one of this stage's operations (`getLoginPage`,
`getShellHome`, `getShellPage`, `getLogo`): 11 of 397, each on the seed's
accounts and two-factor policy at the seed's `now`, compared as the
contract's README says (status, the listed headers with their
exceptions, the bootstrap or the body with placeholders) and held to the
statuses `openapi.json` documents. The actor's sign-in, which the
contract does through the API, is a session saved as the sign-in will
save it, until the API lands. The other 386 need the API.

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
