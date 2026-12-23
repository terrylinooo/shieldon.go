# Porting Shieldon 3.x Core to Go

This repository ports **Shieldon 3.x Core** (`src/Core` of
<https://github.com/terrylinooo/shieldon>, branch `3.x`) to Go. The PHP code is
the source of truth for behaviour; `src/Laravel` is out of scope.

The aim is behaviour parity (same detection semantics, defaults, thresholds,
ordering, error conditions, data formats and stored schema) with idiomatic Go
design, not a line-by-line transliteration. Every intentional difference from
PHP is listed under [Deviations from PHP](#deviations-from-php).

The admin panel (`src/Laravel` in PHP, the frontend and `contracts/panel`)
is ported apart: [PANEL.md](PANEL.md) says what is copied, how it is
built and served, and what differs.
The configuration layer (package `setup`: the `database`, `counters` and
panel sections of the PHP package's `config/shieldon.php`, which is
Laravel's) is Go-only as well; README "Choosing the storage" describes
it. Its configuration keys are the ports' shared ones; the names a port
copying the rest should keep are `Build` returning the stores as a
`Shieldon` (`Migrate`, `Firewall`, `PanelOptions`, `Panel`, and the
stores as fields), the `Command` of `migrate` and `admin`, and the file
driver's `panel-accounts.json`, `panel-two-factor-policy.json` and
`cache/`. `TemporaryBans`, `Challenges`, `Tables` and
`DefaultBanSeconds` are Go conveniences, not yet agreed with
shieldon.js and shieldon.py.

## Gates

`scripts/check.sh` is the only gate, run locally and in CI
(`.github/workflows/ci.yml`, Go 1.24 / 1.26 / 1.27). It mirrors the PHP
project's `composer check` (Pint, PHPStan level 8, Pest with `--min=100`, the
Pest architecture suite):

| PHP gate | Go gate |
| --- | --- |
| Pint (`composer lint`) | `gofmt -l` prints nothing |
| PHPStan level 8 (`composer analyse`) | `go vet ./...` and staticcheck (pinned in `check.sh`, run with `go run`, never in `go.mod`; `staticcheck.conf` keeps the defaults less ST1005, because error messages are kept verbatim from PHP) |
| `tests/ArchTest.php` | `architecture_test.go` |
| Pest, `--coverage --min=100` | `go test -race -covermode=atomic -coverpkg=./...`, then `scripts/coverage.go` fails below 100.0% |

Coverage is measured across the whole module (`-coverpkg=./...`), as PHP
measures the whole suite against `src/`. The only way to leave a block out is
a trailing line comment `// coverage:ignore <reason>` on the line the block
starts, for a genuinely unreachable platform branch. `scripts/coverage.go`
reads the marker from the parsed comments (text in a string literal does not
count), rejects a marker without a reason, prints every ignored block, and
fails on a profile that counts no statements. Every file that uses the marker
must be named (in backticks) under [Deviations](#deviations-from-php);
`architecture_test.go` checks that.

The SQL stores also run on real MySQL and PostgreSQL servers, which the
module cannot reach without a driver: `integration/` is a module of its own
(`github.com/terrylinooo/shieldon.go/integration`, `replace`d onto this
one), so its drivers (`go-sql-driver/mysql`, `lib/pq`) never reach this
`go.mod`. Its tests run the store suites of `internal/storetest` and the
schema on each engine named by `SHIELDON_TEST_MYSQL_DSN` /
`SHIELDON_TEST_POSTGRES_DSN`, each case on tables of its own, and skip
without one; CI's `sql-engines` job runs them against service containers
(MySQL 8.4, PostgreSQL 17) with `SHIELDON_TEST_ENGINES_REQUIRED` set, so a
missing DSN fails there. `check.sh` does not run it (it needs the drivers
and the servers); the architecture test skips nested modules.

`architecture_test.go` holds the `TestArch*` tests (`check.sh` runs them with
`-run '^TestArch'`). Each rule is a checker over a source tree; it runs on the
module, where it must find nothing, and on the fixtures in `testdata/arch`,
where it must find exactly the planted violations. It enforces:

| PHP rule (`tests/ArchTest.php`) | Go rule |
| --- | --- |
| core stays framework-agnostic | `go.mod` has no `require` lines; every import (tests included) and every transitive dependency (`go list -deps -test`) is stdlib or this module |
| contracts are interfaces | package `contracts` declares only interface types (no structs, funcs, vars or consts) and imports no module package |
| no debugging leftovers (`dd`, `dump`, `var_dump`, `print_r`, `ray`) | library code (not tests, not `scripts/`) calls no `print`/`println`, `fmt.Print*`, `fmt.Fprint*` on `os.Stdout`/`os.Stderr`, nothing from stdlib `log`, and no `os.Exit`; package names are resolved through the imports, so aliases are caught. Logging goes through an injected `*slog.Logger` |
| the enums folder holds only enums | package `enums` declares no package-level variables (types, constants, functions and methods are allowed) |
| actions / queries / alerts depend only on Core and PSR | covered by the stdlib-or-module rule; in addition a dependency-direction map keeps the leaves leaves: `enums`, `contracts`, `clock` and `auth` import no module package, `ipnet`, `access` and `branding` only `enums`, `dispatch` only `contracts`, `dns` only `contracts` and `ipnet`, `events` only `edge/edgeresult` (the sync results, not the edge providers), `enums`, `inspection` and `rules`, `components` only `enums`, `inspection`, `ipnet` and the internal string, glob and path helpers, `pipeline` only `components`, `enums`, `inspection`, the built-in stages' packages and what the catalog builds them with (`clock`, `contracts`, `dns`, `honeypot`, `ipnet`, `probes`, `rules`, `settings`, `storage`). `captcha` only `contracts`, `inspection`, `internal/phpstr` and `ipnet`; `settings`, `actions` and `middleware` as `moduleImportsAllowed` lists them, and no library package but `middleware` itself imports `middleware` (`checkMiddlewareIsTop`). Every library package has an entry (the root's, the `Firewall`, is `""`: only `clock`, `contracts`, `events`, `inspection` and `rules`); a package without one fails the gate, so a new package is placed in the order deliberately |
| enums live only in the enums folder | outside `enums`, no package declares a type over a string or integer together with constants of that type (typed constants, `iota` runs and conversions such as `Level(1)` all count; tests are exempt) |
| (Go only) | no package name shadows a stdlib package (`ipnet`, not `net`; `httpx`, not `http`) |
| (Go only) | `panic` only with an `// unreachable:` justification on the line above |
| (Go only) | `scripts/coverage.go` itself fails on an empty profile, an uncovered block, a marker without a reason and a marker inside a string (`TestArchCoverageGate`) |

PHP rules that translate to Go but have nothing to check yet are enforced in
the stage that adds the code they govern:

| PHP rule | Go enforcement | Stage |
| --- | --- | --- |
| rules are stages, filters are stages | a compile-time assertion `var _ inspection.DescribedStage = (*X)(nil)` per check and filter, next to its type | 2 |
| the shared rule SQL stays inside the storage layer (`RuleSql`) | the rule SQL (`ruleSQLActive`, `ruleSQLRecordAttempt`, `ruleSQLEscalate`) is unexported in `storage/sqlstore` | 4 |

PHP architecture rules that are about PHP itself (`declare(strict_types=1)`,
`final`, `readonly`, invokable actions, Eloquent models) have no Go
counterpart: Go types are not extensible, and value types are made immutable
by unexported fields.

## Conventions

### Layout and naming

- Module `github.com/terrylinooo/shieldon.go`, `go 1.24`; root package
  `shieldon` (the `Firewall`), one sub-package per PHP namespace. Package
  names are lower case, single words; files are `snake_case.go` of the PHP
  class name (`IpAddress.php` -> `ipnet/ip_address.go`).
- Package mapping: `Net` -> `ipnet`, `Http` -> `httpx`, `Inspection/Rules` ->
  `inspection/checks` (avoids a second package named `rules` next to
  `Core/Rules` -> `rules`), `Storage/Pdo` -> `storage/sqlstore`,
  `Storage/SimpleCache` -> `storage/cachestore`; the rest keep their PHP name
  in lower case.
- A PHP class name that repeats its package's name drops the repetition
  (`Pipeline\PipelineLayout` -> `pipeline.Layout`, `PipelineEntry` ->
  `pipeline.Entry`, `PipelineTrial` -> `pipeline.Trial`, `PipelineRefused`
  -> `pipeline.RefusedError`, `OrderJudge` -> `pipeline.Judge`,
  `Components\ComponentStage` -> `components.Stage`,
  `Contracts\ComponentRepository` -> `components.Repository`); the doc
  comment names the PHP class. Files keep the PHP class name
  (`pipeline/pipeline_layout.go`).
- Identifiers follow Go initialisms: `IpAddress` -> `IPAddress`,
  `RdnsRule` -> `RDNSRule`, `CloudflareIpList` -> `CloudflareIPList`, `Url` -> `URL`,
  `Id` -> `ID`; the enums too (`AwsWafScope` -> `enums.AWSWAFScope`,
  `AzureWafPolicyType` -> `enums.AzureWAFPolicyType`, renamed in stage 7
  to match the edge drivers' `AWSWAFConfig`).
- Enums are typed string constants in package `enums`
  (`type Reason string; const ReasonManualBan Reason = "manual_ban"`), using
  the PHP backing values verbatim. An `int`-backed PHP enum becomes a typed
  `int`. PHP `cases()` -> a function returning the ordered slice; `tryFrom`
  -> `ParseX(string) (X, bool)`. Behaviour that refers to other packages (for
  example `AlertKind` mapping events, `Role` mapping `Permissions`) moves to
  the package that owns those types, because `enums` must stay a leaf.
- Tests keep a recognisable name: Pest `it('bans after five attempts')` ->
  `TestBansAfterFiveAttempts` or a subtest `t.Run("bans after five
  attempts", ...)` in a table. Every PHP test case has an equivalent.
- Test fakes (`tests/Core/Fakes`) -> `internal/fakes` (shared) or
  `*_test.go` helpers (used by one package). `internal/fakes` is library code
  for the coverage gate, so it must be covered too.
- PHP string built-ins whose Go counterparts follow Unicode (`trim`,
  `strtolower`) go through `internal/phpstr`, which reproduces PHP byte for
  byte.
- PHP's `parse_url()` is `internal/phpurl` (a port of
  `php_url_parse_ex2()`), not `net/url`, wherever PHP's reading of a URL is
  observable: the request path, the AWS signature, the alerts' redaction.

### Errors and exceptions

| PHP | Go |
| --- | --- |
| `InvalidArgumentException` subclass (`InvalidSetting`, `InvalidComponent`, `PipelineRefused`, ...) | exported error type, e.g. `*settings.InvalidSettingError`, matched with `errors.As`; constructors that validate return `(T, error)` |
| plain `InvalidArgumentException` for a bad argument | sentinel or `fmt.Errorf` wrapping a package sentinel (`ErrInvalidIP`), matched with `errors.Is` |
| `RuntimeException` subclass (`AlertFailed`, `EdgeSyncFailed`, `UnreadableSecret`) | exported error type returned from the I/O call; wraps the cause (`Unwrap`) |
| `?T` meaning "not found" | `(T, bool)` or a nil pointer, never an error |
| exception message text | kept verbatim where tests or users see it; never contains secrets (tokens, keys, webhook URLs, CAPTCHA answers) |

One convention for every package: an exported sentinel with a `pkg: ...`
message (`ipnet.ErrInvalidRange`, `access.ErrInvalidPermission`,
`auth.ErrNotBase32`, `dns.ErrInvalidTTL`) for `errors.Is`, wrapped by a
typed error whose `Error()` is the PHP sentence. The typed error is
unexported unless callers need its fields; then it is exported and matched
with `errors.As` instead (`*branding.InvalidLogoError` with `Problem`, and
`*enums.UnknownTrustedEdgeError` with `Name`, which has no sentinel because
`enums` declares no variables).

No panics for expected failures. A panic is allowed only on a path that
cannot happen (marked `// unreachable:`), e.g. `crypto/rand` failing.

### PSR interfaces -> local interfaces

Small interfaces, defined by this module, satisfied by stdlib types where
possible. Every I/O method takes `context.Context` first and returns an error.
The one exception is `contracts.HTTPClient`, which has the shape of
`(*http.Client).Do`: the context travels on the request
(`http.NewRequestWithContext`), so callers build requests with their ctx.

| PHP | Go |
| --- | --- |
| PSR-20 `ClockInterface` / `Contracts\Clock` | `contracts.Clock { Now() time.Time }`; `clock.System`, `clock.Frozen` |
| PSR-14 `EventDispatcherInterface`, `StoppableEventInterface` | `contracts.EventDispatcher { Dispatch(ctx, event any) error }`, `contracts.StoppableEvent`; `dispatch.EventDispatcher` |
| PSR-16 `CacheInterface` | `contracts.Cache` (Get/Set/Delete with ctx, `[]byte` values and a `time.Duration` TTL) used by `dns.CachedResolver` and `storage/cachestore`. TTL semantics follow PSR-16: a ttl of zero or less means already expired (the cache deletes the key); Core always passes a positive ttl, and `storage/cachestore` (stage 4) must never pass 0 for a live entry |
| PSR-18 `ClientInterface` + PSR-17 factories | `contracts.HTTPClient { Do(*http.Request) (*http.Response, error) }`, satisfied by `*http.Client` |
| PSR-7 `ServerRequestInterface` | `*http.Request` (`httpx.VisitorFactory.FromRequest`) |
| PSR-3 logger (optional in PHP) | `*slog.Logger` (optional; nil means silent) |
| `HostnameResolver` (DNS) | `contracts.HostnameResolver`; `dns.SystemResolver` uses `net.DefaultResolver` |
| `CounterStore`, `SettingsRepository`, `FormPoster` | interfaces in `contracts` (they name no module types) |

Go forbids import cycles, so `Contracts` interfaces that name module value
types move next to those types: `RuleRepository` -> `rules`,
`LogRepository` -> `logs`, `ComponentRepository` -> `components`,
`AppRoutes` -> `probes`, `SecretBox` -> `settings`, `AlertSender`,
`AlertWriter`, `WebhookPoster` -> `alerts`, `EdgeBlocklist`, `EdgeHttp`,
`EdgeStateRepository` -> `edge`. Only dependency-free interfaces stay in
`contracts`. Known PHP cycles to break the same way:

- `Http\EdgeRanges` uses `Edge\EdgeSafety::RESERVED` -> the reserved list
  moves to `ipnet.ReservedRanges`; `edge.EdgeSafety` uses it from there.
- `Inspection\BanRequest`, `Inspection\Rules\HoneypotRule` (Go
  `inspection/checks`) and `Settings\SettingsSchema` use
  `Actions\BanIp::MAX_SECONDS` (and `AllowIp::MAX_SECONDS` aliases it) ->
  `inspection.MaxBanSeconds`, which `rules` reads too.
- `Events\EdgeSynced` (needs `Edge\EdgeSyncResult`) while the edge
  drivers share code with `alerts`, which imports `events` -> decided in
  stage 7: what they share (the secret holder, the truncation, the safe
  naming of errors) moved from `alerts` to `internal/vault`,
  `internal/textlimit` and `internal/errname`, so `edge` imports neither
  `alerts` nor `events` (`TestArchModuleImports` holds it to that), and
  `events.EdgeSynced` can name `edge.SyncResult`. `events` has `edge` in
  its `moduleImportsAllowed` entry since stage 8, which ported
  `events/edge_synced.go`, `actions/sync_edge.go` and
  `actions/keep_off_edge.go` with the rest of `Settings`, `Events` and
  `Actions`.
- `tests/Core/Fakes/FakeCaptcha.php` cannot live in `internal/fakes`:
  `captcha`'s internal tests import `internal/fakes`, so `internal/fakes`
  importing `captcha` would be a cycle. It is `internal/fakes/fakecaptcha`.

### Types

| PHP | Go |
| --- | --- |
| `DateTimeImmutable` | `time.Time`, always UTC, truncated to whole seconds where PHP goes through `Clock\Timestamp` (the stored schema is Unix seconds) |
| `?DateTimeImmutable` | `time.Time` with the zero value meaning null (`IsZero`); Unix 0 is not the zero `time.Time`, so no value is lost |
| `int` seconds (TTL, windows) | `int` / `int64` seconds where stored or configured, `time.Duration` only in Go-only APIs |
| PHP arrays as lists | slices, order preserved |
| PHP arrays as maps | maps for lookup; a slice of pairs wherever PHP iteration order is observable |
| `readonly` value class with `with*()` | struct with unexported fields and methods returning a modified copy |
| `json_encode` | `encoding/json` with `SetEscapeHTML(false)` and PHP's flags matched (`JSON_UNESCAPED_SLASHES`, `JSON_UNESCAPED_UNICODE`) wherever output is stored or compared |
| PCRE (`preg_match`) | `regexp` (RE2). Patterns are ported to RE2; any PCRE-only feature (look-around, back-references) is rewritten and noted below |
| `PDO` | `database/sql` with a caller-supplied `*sql.DB` and an `enums.Dialect` (MySQL, PostgreSQL, SQLite). The module ships no driver (no dependencies); the caller imports one. SQL text, placeholders and the schema (`PdoSchema`) match PHP |
| GD (`imagecreate`, `imagestring`, `imagepng`) | `image`, `image/draw`, `image/png`; GD's built-in bitmap font is embedded as a Go byte table, since the stdlib has no fonts |
| `ext-openssl` (Google service account RS256) | `crypto/rsa`, `crypto/x509`, `encoding/pem` |
| `hash_hmac`, `hash` | `crypto/hmac`, `crypto/sha256`, `crypto/sha1` |
| `random_bytes`, `random_int` | `crypto/rand` only (CSPRNG for all randomness) |
| `hash_equals` | `crypto/subtle.ConstantTimeCompare` / `hmac.Equal` for every secret, token and answer comparison |
| Captcha `scripts/*.js`, `styles/*.css` | copied verbatim into `captcha/assets/`, loaded with `go:embed` |
| `Http/EdgeRanges/*.php` (generated range data) | `httpx/edge_ranges_*.go`, same data and order; `edge_ranges_test.go` checks each file is written as its `goSource` writes it. A refreshed copy is JSON (`<edge>.json`), see Deviations |

### Sync and async

PHP runs synchronously, one request per process. The Go API is synchronous
too: every call returns when its work is done, and the library starts no
goroutines of its own. Work PHP defers to the end of a request
(`DeferredAlerts`) is sent explicitly (`DeferredAlerts.Send(ctx)`), which the middleware
does after the wrapped handler returns (`middleware.Options.Alerts`), flushing the response
first when alerts are pending (PHP's `fastcgi_finish_request()`); without the middleware
the caller does. Alerts are
detached from the request's cancellation (`context.WithoutCancel` in
`SendBanAlerts.Handle`, `Flush` and `DeferredAlerts.Send`, values kept): net/http
cancels a request's context when the client hangs up, and a client that trips a
ban and drops the connection must not keep the alert from going out. PHP keeps
running after the client aborts, so this is parity; the HTTP client's timeout
still bounds the wait. Shared state (in-memory stores, the
CAPTCHA and DNS caches) is safe for concurrent use (`sync.Mutex`), because one
Go process serves many requests at once; tests run with `-race`.

### Middleware

Stage 8 adds package `middleware` (Go only: PHP's Core has no HTTP layer,
its front controller lives in the docs and `PlainPhpSetupTest`):
`middleware.New(firewall, options)` returns a `func(http.Handler)
http.Handler`, usable as it is from `net/http`, Chi and Gorilla, from Echo
through `echo.WrapMiddleware`, from Fiber through its `adaptor`, and from
Gin through a few lines (`docs/guide/frameworks.md`), with no dependency on any
of them. It does what the PHP front controller of
`docs/3.x/without-laravel.md` does: allowed requests reach the handler; a
challenge shows the CAPTCHA's form (403), a posted answer
(`shieldon_challenge`) goes to `Options.Challenges`, a small
`middleware.ChallengeResolver` interface that `*actions.ResolveChallenge`
satisfies, and a solved one is redirected (303) to the same URL; deny
answers 403 and queue 503, with `Retry-After` when the verdict's visible
context has `retry_after` (any integer type; the built-in online limit
gives none). The pages are rendered
by an `html/template` default or the caller's `RenderFunc`. A request that
cannot be inspected answers 503 (fail closed) unless `FailOpen` is set;
a challenge whose form cannot be drawn or whose answer cannot be checked
against the rule store answers 503 whatever `FailOpen` says. Deferred
alerts are sent after the handler returns, once the response is flushed.

## Stage plan

Stages follow the dependency order of `src/Core`; each stage ports its
PHP files and every test under its test paths, and ends with
`scripts/check.sh` green.

| Stage | Scope (PHP) | Go packages |
| --- | --- | --- |
| 0 | Gates: `check.sh`, CI, architecture test, coverage gate, metadata, this file | root (placeholder `UserAgent`) |
| 1 | `Enums`, the `Contracts` that name no later module (`Clock`, `CounterStore`, `HostnameResolver`, `FormPoster`, `SettingsRepository`, plus the PSR-14/16/18 interfaces), `Clock`, `Net`, `Dns`, `Dispatch`, `Access`, `Auth`, `Branding`, and the `Events` that name no later module (`CountersReset`, `ExpiredPruned`, `SettingsUpdated`) | `enums`, `contracts`, `clock`, `ipnet`, `dns`, `dispatch`, `access`, `auth`, `branding`, `events`, `internal/fakes`, `internal/phpstr` |
| 2 | `Http` (incl. `EdgeRanges` data, `VisitorFactory`), `Inspection` (`Visitor`, `Verdict`, `Stage`, `StageDescription`, `DescribedStage`, `Resettable`, `BanRequest`, `Tripwire`, `InspectionPipeline`, `Rules`, `Filters`), `Rules`, `Probes`, `Honeypot`; the in-memory counter store and rule repository the tests run on | `httpx`, `inspection`, `inspection/checks`, `inspection/filters`, `rules`, `probes`, `honeypot`, `storage` (partial), `internal/glob`, `internal/requestpath`, `internal/atomicfile` |
| 3 | `Components` (with `Contracts\ComponentRepository`), `Pipeline`, `Firewall` and the three events it dispatches (`IpBanned`, `BanEscalated`, `VisitorBlocked`) | `components`, `pipeline`, `shieldon`, `events` (partial) |
| 4 | `Storage` (in-memory, PDO, SimpleCache) with the shared store suites of `tests/Contracts`, `Logs`, `Queries`, and the edge values and `Contracts\EdgeStateRepository` the edge state stores name | `storage`, `storage/sqlstore`, `storage/cachestore`, `storage/filecache`, `logs`, `queries`, `edge` (partial), `internal/edgestate`, `internal/paging`, `internal/storeerr`, `internal/storetest` |
| 5 | `Captcha` (image, slider, proof of work, reCAPTCHA v2/v3, Turnstile, HTML, assets; moved from stage 6, see the notes) | `captcha`, `internal/fakes` (`FormPoster`) |
| 6 | `Alerts` (Slack, Discord, Telegram, throttle, deferred; moved from stage 7, see the notes). Planned here too and delivered in stage 8: `Settings` (with `Contracts\SecretBox`; moved from stage 4), the other `Events` (they carry rules, visitors, verdicts), `Actions` | `alerts` |
| 7 | `Edge` (Cloudflare, AWS WAF, Azure WAF, Google Cloud Armor, sync), `PlainPhpEdgeTest` (moved from stage 8, see the notes) | `edge`, `internal/vault`, `internal/textlimit`, `internal/errname` (moved out of `alerts`) |
| 8 | the rest of stage 6 (`Settings` with `Contracts\SecretBox`, the other `Events`, `Actions`, `FakeCaptcha`, `ReversingSecretBox`), net/http middleware, plain-PHP end-to-end tests (`PlainPhp*Test`), `ReleaseTest`, `CoverageEdgesTest`, README and docs | `settings`, `events`, `actions`, `middleware`, `internal/fakes/fakecaptcha`, root tests, `docs/` |

## Checklist

Status per PHP file: `todo` or `done`. Since stage 8 every row is
`done`; `src/Laravel` is out of scope and has no rows. Target paths are
the Go files the stage settled on.

| PHP file | Go target | Stage | Status |
| --- | --- | --- | --- |
| `src/Core/Access/Permissions.php` | `access/permissions.go` | 1 | done |
| `src/Core/Actions/AllowIp.php` | `actions/allow_ip.go` | 8 | done |
| `src/Core/Actions/ArrangePipeline.php` | `actions/arrange_pipeline.go` | 8 | done |
| `src/Core/Actions/BanIp.php` | `actions/ban_ip.go` | 8 | done |
| `src/Core/Actions/KeepOffEdge.php` | `actions/keep_off_edge.go` | 8 | done |
| `src/Core/Actions/PruneExpired.php` | `actions/prune_expired.go` | 8 | done |
| `src/Core/Actions/ResetCounters.php` | `actions/reset_counters.go` | 8 | done |
| `src/Core/Actions/ResolveChallenge.php` | `actions/resolve_challenge.go` | 8 | done |
| `src/Core/Actions/RevokeAllow.php` | `actions/revoke_allow.go` | 8 | done |
| `src/Core/Actions/SyncEdge.php` | `actions/sync_edge.go` | 8 | done |
| `src/Core/Actions/UnbanIp.php` | `actions/unban_ip.go` | 8 | done |
| `src/Core/Actions/UpdateSettings.php` | `actions/update_settings.go` | 8 | done |
| `src/Core/Alerts/Alert.php` | `alerts/alert.go` (`Alert`, `Detail`) | 6 | done |
| `src/Core/Alerts/AlertChannels.php` | `alerts/alert_channels.go` (`Channels`, `Channel`, `ChannelFactory`, `Delivery`; `NewChannels`, `BuildChannels`, `FromSettings`) | 6 | done |
| `src/Core/Alerts/AlertComposer.php` | `alerts/alert_composer.go` (`Composer`, `ComposerConfig`, `DefaultMessages`) | 6 | done |
| `src/Core/Alerts/AlertFailed.php` | `alerts/alert_failed.go` (`*FailedError`, sentinel `ErrFailed`; factories `InvalidRequest`, `Unreachable`, `RefusedWithStatus`) | 6 | done |
| `src/Core/Alerts/AlertLog.php` | `alerts/alert_log.go` (`Describe`, `ReportFunc`) | 6 | done |
| `src/Core/Alerts/AlertThrottle.php` | `alerts/alert_throttle.go` (`Throttle`, `ThrottleConfig`) | 6 | done |
| `src/Core/Alerts/DeferredAlerts.php` | `alerts/deferred_alerts.go` | 6 | done |
| `src/Core/Alerts/DiscordWebhookSender.php` | `alerts/discord_webhook_sender.go` (`DiscordPayload`) | 6 | done |
| `src/Core/Alerts/InvalidAlertSetting.php` | `alerts/invalid_alert_setting.go` (`*InvalidSettingError`, sentinel `ErrInvalidSetting`) | 6 | done |
| `src/Core/Alerts/Psr18WebhookPoster.php` | `alerts/http_webhook_poster.go` (`HTTPWebhookPoster`) | 6 | done |
| `src/Core/Alerts/Secret.php` | `internal/vault/vault.go` (`vault.Secret`; moved there in stage 7 so `edge` shares it), aliased as `alerts.Secret` / `alerts.NewSecret` in `alerts/secret.go` | 6 | done |
| `src/Core/Alerts/SendBanAlerts.php` | `alerts/send_ban_alerts.go` (`Throttled`, `Unthrottled`, `BanAlertsConfig`) | 6 | done |
| `src/Core/Alerts/SlackWebhookSender.php` | `alerts/slack_webhook_sender.go` (`SlackPayload`) | 6 | done |
| `src/Core/Alerts/Suppressed.php` | `alerts/suppressed.go` | 6 | done |
| `src/Core/Alerts/TelegramBotSender.php` | `alerts/telegram_bot_sender.go` (`TelegramPayload`) | 6 | done |
| `src/Core/Alerts/ThrottleDecision.php` | `alerts/throttle_decision.go` | 6 | done |
| `src/Core/Alerts/Truncate.php` | `internal/textlimit/textlimit.go` (`textlimit.Truncate`; moved there in stage 7 so `edge` shares it), wrapped by the unexported `truncate` in `alerts/truncate.go` | 6 | done |
| `src/Core/Alerts/WebhookUrl.php` | `alerts/webhook_url.go` (unexported `assertHTTPS`) | 6 | done |
| `src/Core/Auth/Base32.php` | `auth/base32.go` | 1 | done |
| `src/Core/Auth/RecoveryCodes.php` | `auth/recovery_codes.go` | 1 | done |
| `src/Core/Auth/Totp.php` | `auth/totp.go` | 1 | done |
| `src/Core/Branding/InvalidLogo.php` | `branding/invalid_logo.go` (`InvalidLogoError`) | 1 | done |
| `src/Core/Branding/Logo.php` | `branding/logo.go` | 1 | done |
| `src/Core/Captcha/CaptchaInterface.php` | `captcha/captcha.go` (interface `Captcha`; the shared token MAC, field reading and errors), `captcha/random.go` (`crypto/rand` for `random_int` / `random_bytes`) | 5 | done |
| `src/Core/Captcha/FormOptions.php` | `captcha/form_options.go` | 5 | done |
| `src/Core/Captcha/HasStyles.php` | `captcha/captcha.go` (interface `HasStyles`) | 5 | done |
| `src/Core/Captcha/Html.php` | `captcha/html.go` | 5 | done |
| `src/Core/Captcha/ImageCaptcha.php` | `captcha/image_captcha.go`, `captcha/image_font.go` (GD font 5 glyphs), `captcha/raster.go` (the drawing GD did) | 5 | done |
| `src/Core/Captcha/ProofOfWorkCaptcha.php` | `captcha/proof_of_work_captcha.go` | 5 | done |
| `src/Core/Captcha/Psr18FormPoster.php` | `captcha/http_form_poster.go` (`HTTPFormPoster`) | 5 | done |
| `src/Core/Captcha/ReCaptcha.php` | `captcha/recaptcha.go` | 5 | done |
| `src/Core/Captcha/ReCaptchaV3.php` | `captcha/recaptcha_v3.go` | 5 | done |
| `src/Core/Captcha/SiteVerification.php` | `captcha/site_verification.go` | 5 | done |
| `src/Core/Captcha/SliderCaptcha.php` | `captcha/slider_captcha.go`, `captcha/slider_draw.go`, `captcha/slider_background.go`, `captcha/owner_unix.go`, `captcha/owner_other.go` | 5 | done |
| `src/Core/Captcha/Turnstile.php` | `captcha/turnstile.go` | 5 | done |
| `src/Core/Captcha/scripts/challenge-form.js` | `captcha/assets/scripts/challenge-form.js` (go:embed, copied verbatim) | 5 | done |
| `src/Core/Captcha/scripts/inline.js` | `captcha/assets/scripts/inline.js` (go:embed, copied verbatim) | 5 | done |
| `src/Core/Captcha/scripts/proof-of-work.js` | `captcha/assets/scripts/proof-of-work.js` (go:embed, copied verbatim) | 5 | done |
| `src/Core/Captcha/scripts/slider.js` | `captcha/assets/scripts/slider.js` (go:embed, copied verbatim) | 5 | done |
| `src/Core/Captcha/styles/slider.css` | `captcha/assets/styles/slider.css` (go:embed, copied verbatim) | 5 | done |
| `src/Core/Clock/FrozenClock.php` | `clock/frozen_clock.go` | 1 | done |
| `src/Core/Clock/SystemClock.php` | `clock/system_clock.go` | 1 | done |
| `src/Core/Clock/Timestamp.php` | `clock/timestamp.go` (`clock.At`, `Truncate`, `Nullable`) | 1 | done |
| `src/Core/Components/Component.php` | `components/component.go` (`Definition` is the stored form) | 3 | done |
| `src/Core/Components/ComponentStage.php` | `components/component_stage.go` (`Stage`) | 3 | done |
| `src/Core/Components/Condition.php` | `components/condition.go` (`ConditionData` is the stored form) | 3 | done |
| `src/Core/Components/Glob.php` | `internal/glob/glob.go` (shared by `probes` and, later, `components`) | 2 | done |
| `src/Core/Components/InvalidComponent.php` | `components/invalid_component.go` (`InvalidComponentError`, `ErrInvalidComponent`) | 3 | done |
| `src/Core/Contracts/AlertSender.php` | `alerts/sender.go` (interface `alerts.Sender`) | 6 | done |
| `src/Core/Contracts/AlertWriter.php` | `alerts/writer.go` (interface `alerts.Writer`) | 6 | done |
| `src/Core/Contracts/AppRoutes.php` | `probes/app_routes.go` (interface AppRoutes) | 2 | done |
| `src/Core/Contracts/Clock.php` | `contracts/clock.go` | 1 | done |
| `src/Core/Contracts/ComponentRepository.php` | `components/repository.go` (interface `Repository`) | 3 | done |
| `src/Core/Contracts/CounterStore.php` | `contracts/counter_store.go` | 1 | done |
| `src/Core/Contracts/EdgeBlocklist.php` | `edge/blocklist.go` (interface `edge.Blocklist`, with `PauseFunc`) | 7 | done |
| `src/Core/Contracts/EdgeHttp.php` | `edge/blocklist.go` (interface `edge.Sender`) | 7 | done |
| `src/Core/Contracts/EdgeStateRepository.php` | `edge/state_repository.go` (`edge.StateRepository`; ported early for the edge state stores) | 4 | done |
| `src/Core/Contracts/FormPoster.php` | `contracts/form_poster.go` | 1 | done |
| `src/Core/Contracts/HostnameResolver.php` | `contracts/hostname_resolver.go` | 1 | done |
| `src/Core/Contracts/LogRepository.php` | `logs/repository.go` (`logs.Repository`) | 4 | done |
| `src/Core/Contracts/RuleRepository.php` | `rules/repository.go` (interface RuleRepository) | 2 | done |
| `src/Core/Contracts/SecretBox.php` | `settings/secret_box.go` (interface `SecretBox`; with the Go-only `AESGCMBox`, see Deviations) | 8 | done |
| `src/Core/Contracts/SettingsRepository.php` | `contracts/settings_repository.go` | 1 | done |
| `src/Core/Contracts/WebhookPoster.php` | `alerts/webhook_poster.go` (interface `alerts.WebhookPoster`) | 6 | done |
| `src/Core/Dispatch/EventDispatcher.php` | `dispatch/event_dispatcher.go` | 1 | done |
| `src/Core/Dns/CachedResolver.php` | `dns/cached_resolver.go` | 1 | done |
| `src/Core/Dns/ForwardConfirmation.php` | `dns/forward_confirmation.go` (`dns.PointsBack`) | 1 | done |
| `src/Core/Dns/SystemResolver.php` | `dns/system_resolver.go` | 1 | done |
| `src/Core/Edge/AccessToken.php` | `edge/access_token.go` (unexported `accessToken`, `tokenFromResponse`) | 7 | done |
| `src/Core/Edge/AwsSigV4.php` | `edge/aws_sig_v4.go` (`AWSSigV4`, `NewAWSSigV4`, `AWSCanonicalRequest`) | 7 | done |
| `src/Core/Edge/AwsWafIpSets.php` | `edge/aws_waf_ip_sets.go` (`AWSWAFIPSets`, `AWSWAFConfig`, `DefaultAWSWAFConfig`) | 7 | done |
| `src/Core/Edge/AzureClientCredentials.php` | `edge/azure_client_credentials.go` | 7 | done |
| `src/Core/Edge/AzureWafPolicy.php` | `edge/azure_waf_policy.go` (`AzureWAFPolicy`, `AzureWAFConfig`, `DefaultAzureWAFConfig`) | 7 | done |
| `src/Core/Edge/CloudflareIpList.php` | `edge/cloudflare_ip_list.go` (`CloudflareIPList`, `CloudflareConfig`, `DefaultCloudflareConfig`, `CloudflareComment`) | 7 | done |
| `src/Core/Edge/DesiredBlocklist.php` | `edge/desired_blocklist.go` (`DesiredBlocklist`, `NewDesiredBlocklist`, `Pushes`) | 7 | done |
| `src/Core/Edge/DesiredSet.php` | `edge/desired_set.go` | 7 | done |
| `src/Core/Edge/EdgeEntry.php` | `edge/edgeresult/entry.go` (`edgeresult.Entry`, re-exported as `edge.Entry` from `edge/edge_entry.go`; ported early for the edge state stores, moved to the leaf `edgeresult` in stage 8) | 4 | done |
| `src/Core/Edge/EdgeJson.php` | `edge/edge_json.go` (unexported; PHP-compatible decoding and an ordered `json_encode` writer) | 7 | done |
| `src/Core/Edge/EdgeLog.php` | `edge/edge_log.go` (`ReportFunc`, `Describe`) | 7 | done |
| `src/Core/Edge/EdgeProviders.php` | `edge/edge_providers.go` (`FromSettings`, `Build`, `ProviderFactory`) | 7 | done |
| `src/Core/Edge/EdgeResponse.php` | `edge/edge_response.go` (`edge.Response`) | 7 | done |
| `src/Core/Edge/EdgeSafety.php` | `edge/edge_safety.go` (`edge.Safety`, `NewSafety`, `TrustedBotFunc`; the reserved list from `ipnet.ReservedRanges`) | 7 | done |
| `src/Core/Edge/EdgeSet.php` | `edge/edge_set.go` (`edge.Set`, `NewSet`) | 7 | done |
| `src/Core/Edge/EdgeSync.php` | `edge/edge_sync.go` (`edge.Sync`, `NewSync`, `Provider`) | 7 | done |
| `src/Core/Edge/EdgeSyncFailed.php` | `edge/edge_sync_failed.go` (`*SyncFailedError`, sentinel `ErrSyncFailed`; factories `InvalidRequest`, `Unreachable`, `Refused`, `SignInRefused`, `TooMany`, `Unexpected`, `OperationFailed`, `StillPending`) | 7 | done |
| `src/Core/Edge/EdgeSyncRecord.php` | `edge/edge_sync_record.go` (ported early for the edge state stores) | 4 | done |
| `src/Core/Edge/EdgeSyncResult.php` | `edge/edgeresult/sync_result.go` (`edgeresult.SyncResult`, re-exported as `edge.SyncResult` from `edge/edge_sync_result.go`; ported early for the edge state stores, moved to the leaf `edgeresult` in stage 8 so that `events` need not import `edge`) | 4 | done |
| `src/Core/Edge/GoogleAddressGroups.php` | `edge/google_address_groups.go` (`GoogleAddressGroups`, `GoogleConfig`, `DefaultGoogleConfig`) | 7 | done |
| `src/Core/Edge/GoogleServiceAccount.php` | `edge/google_service_account.go` | 7 | done |
| `src/Core/Edge/InvalidEdgeSetting.php` | `edge/invalid_edge_setting.go` (`*InvalidSettingError`, sentinel `ErrInvalidSetting`, `NewInvalidSetting`) | 7 | done |
| `src/Core/Edge/Psr18EdgeHttp.php` | `edge/http_edge_client.go` (`HTTPSender`, `NewHTTPSender`) | 7 | done |
| `src/Core/Enums/AccessAction.php` | `enums/access_action.go` | 1 | done |
| `src/Core/Enums/AccessResource.php` | `enums/access_resource.go` | 1 | done |
| `src/Core/Enums/Action.php` | `enums/action.go` | 1 | done |
| `src/Core/Enums/AlertKind.php` | `enums/alert_kind.go`; `fromEvent()` -> `alerts.KindOf` (`alerts/alert_kind.go`, stage 6), since it names the events | 1 | done |
| `src/Core/Enums/AwsWafScope.php` | `enums/aws_waf_scope.go` | 1 | done |
| `src/Core/Enums/AzureMatchVariable.php` | `enums/azure_match_variable.go` | 1 | done |
| `src/Core/Enums/AzureWafPolicyType.php` | `enums/azure_waf_policy_type.go` | 1 | done |
| `src/Core/Enums/ChallengeOutcome.php` | `enums/challenge_outcome.go` | 1 | done |
| `src/Core/Enums/ComponentAction.php` | `enums/component_action.go` | 1 | done |
| `src/Core/Enums/ComponentMatch.php` | `enums/component_match.go` | 1 | done |
| `src/Core/Enums/ConditionField.php` | `enums/condition_field.go` | 1 | done |
| `src/Core/Enums/ConditionOperator.php` | `enums/condition_operator.go` | 1 | done |
| `src/Core/Enums/Dialect.php` | `enums/dialect.go`; `of(PDO)` has no Go counterpart: `sqlstore.NewDatabase` takes the dialect (see Deviations) | 1 | done |
| `src/Core/Enums/EdgeExclusion.php` | `enums/edge_exclusion.go` | 1 | done |
| `src/Core/Enums/FindingSeverity.php` | `enums/finding_severity.go` | 1 | done |
| `src/Core/Enums/IpFamily.php` | `enums/ip_family.go` | 1 | done |
| `src/Core/Enums/LogoFormat.php` | `enums/logo_format.go` | 1 | done |
| `src/Core/Enums/LogoProblem.php` | `enums/logo_problem.go` | 1 | done |
| `src/Core/Enums/OrderProblem.php` | `enums/order_problem.go` | 1 | done |
| `src/Core/Enums/Reason.php` | `enums/reason.go` | 1 | done |
| `src/Core/Enums/Role.php` | `enums/role.go`; `preset()`, `grant()` -> `access/role.go` (`access.Preset`, `access.Grant`) | 1 | done |
| `src/Core/Enums/RuleType.php` | `enums/rule_type.go` | 1 | done |
| `src/Core/Enums/SettingType.php` | `enums/setting_type.go` | 1 | done |
| `src/Core/Enums/StageCost.php` | `enums/stage_cost.go` | 1 | done |
| `src/Core/Enums/StageKind.php` | `enums/stage_kind.go` | 1 | done |
| `src/Core/Enums/StageSource.php` | `enums/stage_source.go` | 1 | done |
| `src/Core/Enums/TrialOutcome.php` | `enums/trial_outcome.go` | 1 | done |
| `src/Core/Enums/TrustedEdge.php` | `enums/trusted_edge.go` | 1 | done |
| `src/Core/Events/AllowRevoked.php` | `events/allow_revoked.go` | 8 | done |
| `src/Core/Events/BanEscalated.php` | `events/ban_escalated.go` | 3 | done |
| `src/Core/Events/CaptchaPassed.php` | `events/captcha_passed.go` | 8 | done |
| `src/Core/Events/CountersReset.php` | `events/counters_reset.go` | 1 | done |
| `src/Core/Events/EdgeSynced.php` | `events/edge_synced.go` | 8 | done |
| `src/Core/Events/ExpiredPruned.php` | `events/expired_pruned.go` | 1 | done |
| `src/Core/Events/IpAllowed.php` | `events/ip_allowed.go` | 8 | done |
| `src/Core/Events/IpBanned.php` | `events/ip_banned.go` (`IPBanned`) | 3 | done |
| `src/Core/Events/IpUnbanned.php` | `events/ip_unbanned.go` | 8 | done |
| `src/Core/Events/SettingsUpdated.php` | `events/settings_updated.go` | 1 | done |
| `src/Core/Events/VisitorBlocked.php` | `events/visitor_blocked.go` | 3 | done |
| `src/Core/Firewall.php` | `firewall.go` (`VERSION` is `shieldon.Version`, see Deviations) | 3 | done |
| `src/Core/Honeypot/InvalidTrapFile.php` | `honeypot/honeypot.go` (`InvalidTrapFileError`, `ErrInvalidTrapFile`) | 2 | done |
| `src/Core/Honeypot/Trap.php` | `honeypot/trap.go` | 2 | done |
| `src/Core/Honeypot/TrapFile.php` | `honeypot/trap_file.go` (`change_time_*.go` per platform) | 2 | done |
| `src/Core/Honeypot/TrapGenerator.php` | `honeypot/trap_generator.go` | 2 | done |
| `src/Core/Honeypot/TrapSet.php` | `honeypot/trap_set.go` | 2 | done |
| `src/Core/Http/EdgeRanges.php` | `httpx/edge_ranges.go` | 2 | done |
| `src/Core/Http/EdgeRanges/aws.php` | `httpx/edge_ranges_aws.go` (generated data) | 2 | done |
| `src/Core/Http/EdgeRanges/azure.php` | `httpx/edge_ranges_azure.go` (generated data) | 2 | done |
| `src/Core/Http/EdgeRanges/cloudflare.php` | `httpx/edge_ranges_cloudflare.go` (generated data) | 2 | done |
| `src/Core/Http/EdgeRanges/google.php` | `httpx/edge_ranges_google.go` (generated data) | 2 | done |
| `src/Core/Http/ProxyRanges.php` | `httpx/proxy_ranges.go` | 2 | done |
| `src/Core/Http/RequestPath.php` | `internal/requestpath/requestpath.go`, wrapped by `httpx/request_path.go` (`RoutedPath`, `NormalizePath`) | 2 | done |
| `src/Core/Http/VisitorFactory.php` | `httpx/visitor_factory.go` | 2 | done |
| `src/Core/Inspection/BanRequest.php` | `inspection/ban_request.go` | 2 | done |
| `src/Core/Inspection/DescribedStage.php` | `inspection/stage.go` (interface DescribedStage) | 2 | done |
| `src/Core/Inspection/Filters/CookieFilter.php` | `inspection/filters/cookie_filter.go` | 2 | done |
| `src/Core/Inspection/Filters/FrequencyFilter.php` | `inspection/filters/frequency_filter.go` | 2 | done |
| `src/Core/Inspection/Filters/MultiSessionFilter.php` | `inspection/filters/multi_session_filter.go` | 2 | done |
| `src/Core/Inspection/Filters/RefererFilter.php` | `inspection/filters/referer_filter.go` | 2 | done |
| `src/Core/Inspection/Filters/SessionLimitFilter.php` | `inspection/filters/session_limit_filter.go` | 2 | done |
| `src/Core/Inspection/Filters/Window.php` | `inspection/filters/window.go` (exported `Window`, used by `checks.TrustedBotRule`) | 2 | done |
| `src/Core/Inspection/InspectionPipeline.php` | `inspection/inspection_pipeline.go` | 2 | done |
| `src/Core/Inspection/Resettable.php` | `inspection/stage.go` (interface Resettable) | 2 | done |
| `src/Core/Inspection/Rules/Fragments.php` | `inspection/checks/checks.go` (`fragmentsFrom`, `findFragment`) | 2 | done |
| `src/Core/Inspection/Rules/HeaderRule.php` | `inspection/checks/header_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/HoneypotRule.php` | `inspection/checks/honeypot_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/IpRule.php` | `inspection/checks/ip_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/ProbeRule.php` | `inspection/checks/probe_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/RdnsRule.php` | `inspection/checks/rdns_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/RuleListRule.php` | `inspection/checks/rule_list_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/TrustedBot.php` | `inspection/checks/trusted_bot.go` | 2 | done |
| `src/Core/Inspection/Rules/TrustedBotRule.php` | `inspection/checks/trusted_bot_rule.go` | 2 | done |
| `src/Core/Inspection/Rules/UserAgentRule.php` | `inspection/checks/user_agent_rule.go` | 2 | done |
| `src/Core/Inspection/Stage.php` | `inspection/stage.go` | 2 | done |
| `src/Core/Inspection/StageDescription.php` | `inspection/stage_description.go` | 2 | done |
| `src/Core/Inspection/Tripwire.php` | `inspection/checks/tripwire.go` | 2 | done |
| `src/Core/Inspection/Verdict.php` | `inspection/verdict.go` | 2 | done |
| `src/Core/Inspection/Visitor.php` | `inspection/visitor.go` | 2 | done |
| `src/Core/Logs/LogEntry.php` | `logs/log_entry.go`, `internal/phpstr/scrub.go` (moved from `logs/scrub.go` in stage 5, shared with `captcha`) | 4 | done |
| `src/Core/Logs/LogQuery.php` | `logs/log_query.go` | 4 | done |
| `src/Core/Net/Hostname.php` | `ipnet/hostname.go` (`NormalizeHostname`, `HostnameWithin`) | 1 | done |
| `src/Core/Net/IpAddress.php` | `ipnet/ip_address.go` | 1 | done |
| `src/Core/Net/IpRange.php` | `ipnet/ip_range.go` | 1 | done |
| `src/Core/Net/IpSet.php` | `ipnet/ip_set.go` | 1 | done |
| `src/Core/Pipeline/BuiltinStages.php` | `pipeline/builtin_stages.go` | 3 | done |
| `src/Laravel/Inspection/PipelineCatalog.php`, `src/Laravel/Inspection/StageFactory.php`, the provider's `InspectionPipeline` and `crawlersCheckedBefore` | `pipeline/catalog.go` (`Catalog`, `Spec`, `Build.RunsBefore`), `pipeline/stage_factory.go` | panel | done |
| `src/Core/Pipeline/OrderFinding.php` | `pipeline/order_finding.go` | 3 | done |
| `src/Core/Pipeline/OrderJudge.php` | `pipeline/order_judge.go` (`pipeline.Judge`) | 3 | done |
| `src/Core/Pipeline/PipelineEntry.php` | `pipeline/pipeline_entry.go` (`Entry`) | 3 | done |
| `src/Core/Pipeline/PipelineLayout.php` | `pipeline/pipeline_layout.go` (`Layout`) | 3 | done |
| `src/Core/Pipeline/PipelineRefused.php` | `pipeline/pipeline_refused.go` (`RefusedError`) | 3 | done |
| `src/Core/Pipeline/PipelineTrial.php` | `pipeline/pipeline_trial.go` (`Trial`) | 3 | done |
| `src/Core/Pipeline/TrialStep.php` | `pipeline/trial_step.go` | 3 | done |
| `src/Core/Probes/DefaultCatalogue.php` | `probes/default_catalogue.go` | 2 | done |
| `src/Core/Probes/InvalidProbePattern.php` | `probes/probes.go` (`InvalidProbePatternError`, `ErrInvalidProbePattern`) | 2 | done |
| `src/Core/Probes/ProbeCatalogue.php` | `probes/probe_catalogue.go` | 2 | done |
| `src/Core/Probes/ProbeMatch.php` | `probes/probe_match.go` | 2 | done |
| `src/Core/Probes/ProbePattern.php` | `probes/probe_pattern.go` | 2 | done |
| `src/Core/Probes/StaticAppRoutes.php` | `probes/app_routes.go` (`StaticAppRoutes`) | 2 | done |
| `src/Core/Queries/DailyCount.php` | `queries/daily_count.go` | 4 | done |
| `src/Core/Queries/Dashboard.php` | `queries/dashboard.go` | 4 | done |
| `src/Core/Queries/DashboardStats.php` | `queries/dashboard_stats.go` | 4 | done |
| `src/Core/Rules/Escalation.php` | `rules/escalation.go` | 2 | done |
| `src/Core/Rules/RequestedBans.php` | `rules/requested_bans.go` | 2 | done |
| `src/Core/Rules/Rule.php` | `rules/rule.go` | 2 | done |
| `src/Core/Rules/TemporaryBans.php` | `rules/temporary_bans.go` | 2 | done |
| `src/Core/Settings/InvalidSetting.php` | `settings/invalid_setting.go` | 8 | done |
| `src/Core/Settings/Setting.php` | `settings/setting.go` | 8 | done |
| `src/Core/Settings/Settings.php` | `settings/settings.go` | 8 | done |
| `src/Core/Settings/SettingsSchema.php` | `settings/settings_schema.go` | 8 | done |
| `src/Core/Settings/UnreadableSecret.php` | `settings/unreadable_secret.go` | 8 | done |
| `src/Core/Storage/EdgeStateValues.php` | `internal/edgestate/edgestate.go` (shared by `storage` and `storage/sqlstore`) | 4 | done |
| `src/Core/Storage/InMemoryCounterStore.php` | `storage/in_memory_counter_store.go` | 4 | done |
| `src/Core/Storage/InMemoryEdgeStateRepository.php` | `storage/in_memory_edge_state_repository.go` | 4 | done |
| `src/Core/Storage/InMemoryLogRepository.php` | `storage/in_memory_log_repository.go` | 4 | done |
| `src/Core/Storage/InMemoryRuleRepository.php` | `storage/in_memory_rule_repository.go` | 4 | done |
| `src/Core/Storage/InMemorySettingsRepository.php` | `storage/in_memory_settings_repository.go` | 4 | done |
| `src/Core/Storage/Paging.php` | `internal/paging/paging.go`, wrapped by `storage/paging.go` (`logs` needs it and cannot import `storage`) | 4 | done |
| `src/Core/Storage/Pdo/Database.php` | `storage/sqlstore/database.go` | 4 | done |
| `src/Core/Storage/Pdo/PdoCounterStore.php` | `storage/sqlstore/pdo_counter_store.go` | 4 | done |
| `src/Core/Storage/Pdo/PdoEdgeStateRepository.php` | `storage/sqlstore/pdo_edge_state_repository.go` | 4 | done |
| `src/Core/Storage/Pdo/PdoLogRepository.php` | `storage/sqlstore/pdo_log_repository.go` | 4 | done |
| `src/Core/Storage/Pdo/PdoRuleRepository.php` | `storage/sqlstore/pdo_rule_repository.go` | 4 | done |
| `src/Core/Storage/Pdo/PdoSchema.php` | `storage/sqlstore/pdo_schema.go` | 4 | done |
| `src/Core/Storage/Pdo/PdoSettingsRepository.php` | `storage/sqlstore/pdo_settings_repository.go` | 4 | done |
| `src/Core/Storage/Pdo/RuleSql.php` | `storage/sqlstore/rule_sql.go` | 4 | done |
| `src/Core/Storage/Pool.php` | `storage/pool.go` (a member listed twice in a corrupt entry is kept once, see Deviations) | 4 | done |
| `src/Core/Storage/SettingValues.php` | `storage/setting_values.go` | 4 | done |
| `src/Core/Storage/SimpleCache/SimpleCacheCounterStore.php` | `storage/cachestore/counter_store.go` | 4 | done |
| `tests/ArchTest.php` | `architecture_test.go` (`TestArch*`) | 0 | done |
| `tests/Contracts/CounterStoreContract.php` (13 cases) | `internal/storetest/counter_store.go` (`storetest.CounterStore(t, invalidArgument, newStore)`) | 4 | done: the \"backs AlertThrottle\" case came with `alerts.Throttle` (stage 6) |
| `tests/Contracts/EdgeStateRepositoryContract.php` (10 cases) | `internal/storetest/edge_state_repository.go` (`storetest.EdgeStateRepository`) | 4 | done |
| `tests/Contracts/LogRepositoryContract.php` (6 cases) | `internal/storetest/log_repository.go` (`storetest.LogRepository`) | 4 | done |
| `tests/Contracts/RuleRepositoryContract.php` (18 cases) | `internal/storetest/rule_repository.go` (`storetest.RuleRepository`) | 4 | done |
| `tests/Contracts/SettingsRepositoryContract.php` (10 cases) | `internal/storetest/settings_repository.go` (`storetest.SettingsRepository`) | 4 | done |
| `tests/Core/Access/PermissionsTest.php` | `access/permissions_test.go` | 1 | done |
| `tests/Core/Actions/AllowIpTest.php` | `actions/allow_ip_test.go` (with `RevokeAllow`'s cases) | 8 | done |
| `tests/Core/Actions/ArrangePipelineTest.php` | `actions/arrange_pipeline_test.go` | 8 | done |
| `tests/Core/Actions/BanIpTest.php` | `actions/ban_ip_test.go` (with `UnbanIp`'s cases) | 8 | done |
| `tests/Core/Actions/KeepOffEdgeTest.php` | `actions/edge_test.go` | 8 | done |
| `tests/Core/Actions/PruneExpiredTest.php` | `actions/prune_and_reset_test.go` | 8 | done |
| `tests/Core/Actions/ResetCountersTest.php` | `actions/prune_and_reset_test.go` | 8 | done |
| `tests/Core/Actions/ResolveChallengeTest.php` | `actions/prune_and_reset_test.go` | 8 | done |
| `tests/Core/Actions/SyncEdgeTest.php` | `actions/edge_test.go` | 8 | done |
| `tests/Core/Actions/UpdateSettingsTest.php` | `actions/update_settings_test.go` | 8 | done |
| `tests/Core/Alerts/AlertComposerTest.php` | `alerts/alert_composer_test.go` | 6 | done |
| `tests/Core/Alerts/AlertTest.php` | `alerts/alert_test.go` | 6 | done |
| `tests/Core/Alerts/AlertThrottleTest.php` | `alerts/alert_throttle_test.go` | 6 | done |
| `tests/Core/Alerts/DeferredAlertsTest.php` | `alerts/deferred_alerts_test.go` | 6 | done |
| `tests/Core/Alerts/SendBanAlertsTest.php` | `alerts/send_ban_alerts_test.go` | 6 | done |
| `tests/Core/Alerts/SendersTest.php` | `alerts/senders_test.go` | 6 | done |
| `tests/Core/Alerts/TruncateTest.php` | `internal/textlimit/textlimit_test.go` (moved with `Truncate` in stage 7) | 6 | done |
| `tests/Core/Auth/TotpTest.php` | `auth/totp_test.go` | 1 | done |
| `tests/Core/Branding/LogoTest.php` | `branding/logo_test.go` (plus `branding/raster_test.go`, header parsing checked against PHP 8.4) | 1 | done |
| `tests/Core/Captcha/HtmlTest.php` | `captcha/html_test.go` | 5 | done |
| `tests/Core/Captcha/ImageCaptchaTest.php` | `captcha/image_captcha_test.go` (and `captcha/raster_test.go`) | 5 | done |
| `tests/Core/Captcha/ProofOfWorkCaptchaTest.php` | `captcha/proof_of_work_captcha_test.go` (fixture copied to `captcha/testdata/`) | 5 | done |
| `tests/Core/Captcha/Psr18FormPosterTest.php` | `captcha/http_form_poster_test.go` | 5 | done |
| `tests/Core/Captcha/ReCaptchaTest.php` | `captcha/recaptcha_test.go` | 5 | done |
| `tests/Core/Captcha/SliderCaptchaTest.php` | `captcha/slider_captcha_test.go`, `captcha/slider_background_test.go`, `captcha/slider_background_unix_test.go` (fixture copied to `captcha/testdata/`) | 5 | done |
| `tests/Core/Clock/FrozenClockTest.php` | `clock/frozen_clock_test.go` | 1 | done |
| `tests/Core/Components/ComponentTest.php` | `components/component_test.go` (the `Glob` cases there too) | 3 | done |
| `tests/Core/CoverageEdgesTest.php` | (spread over the packages it covers; see notes) | 8 | done: "StageCost::rank" in `enums/enums_test.go` (stage 1), "Glob::matches returns false when a middle segment is missing" in `components/component_test.go` (stage 3), "SliderCaptcha background disk cache reads valid entries, ignores corrupt entries and tolerates unwritable cache paths" in `captcha/slider_background_test.go` (stage 5), the `TrapSet` case in `honeypot/trap_set_test.go` (`TestTrapSetFromJSONRejectsSyntacticallyISOLikeButImpossibleCalendarDates`, stage 8) |
| `tests/Core/Dispatch/EventDispatcherTest.php` | `dispatch/event_dispatcher_test.go` | 1 | done |
| `tests/Core/Dns/CachedResolverTest.php` | `dns/cached_resolver_test.go` | 1 | done |
| `tests/Core/Dns/SystemResolverTest.php` | `dns/system_resolver_test.go` | 1 | done |
| `tests/Core/Edge/AwsSigV4Test.php` | `edge/aws_sig_v4_test.go` | 7 | done |
| `tests/Core/Edge/AwsWafIpSetsTest.php` | `edge/aws_waf_ip_sets_test.go` | 7 | done |
| `tests/Core/Edge/AzureWafPolicyTest.php` | `edge/azure_waf_policy_test.go` | 7 | done |
| `tests/Core/Edge/CloudflareIpListTest.php` | `edge/cloudflare_ip_list_test.go` | 7 | done |
| `tests/Core/Edge/DesiredBlocklistTest.php` | `edge/desired_blocklist_test.go` | 7 | done |
| `tests/Core/Edge/EdgeProvidersTest.php` | `edge/edge_providers_test.go` | 7 | done |
| `tests/Core/Edge/EdgeSyncTest.php` | `edge/edge_sync_test.go` | 7 | done |
| `tests/Core/Edge/EdgeValuesTest.php` | `edge/edge_test.go` (the three `EdgeEntry` cases since stage 4; the `EdgeLog` case through `edge.Build`, which reports) | 7 | done |
| `tests/Core/Edge/GoogleAddressGroupsTest.php` | `edge/google_address_groups_test.go` | 7 | done |
| `tests/Core/Edge/Psr18EdgeHttpTest.php` | `edge/http_edge_client_test.go` | 7 | done |
| `tests/Core/Fakes/ArrayCache.php` | `internal/fakes/array_cache.go` | 1 | done |
| `tests/Core/Fakes/FakeAwsWaf.php` | `edge/fakes_test.go` (`fakeAWSWAF`; used by the edge tests only) | 7 | done |
| `tests/Core/Fakes/FakeAzure.php` | `edge/fakes_test.go` (`fakeAzure`; used by the edge tests only) | 7 | done |
| `tests/Core/Fakes/FakeCaptcha.php` | `internal/fakes/fakecaptcha/fakecaptcha.go` (`fakecaptcha.Captcha`; a package of its own, since `captcha`'s internal tests import `internal/fakes`, which therefore cannot import `captcha`) | 8 | done |
| `tests/Core/Fakes/FakeCloudflare.php` | `internal/fakes/fake_cloudflare.go` (`fakes.Cloudflare`, also a `contracts.HTTPClient` for `plain_go_edge_test.go`; `internal/fakes` may import `edge`) | 7 | done |
| `tests/Core/Fakes/FakeEdge.php` | `edge/fakes_test.go` (`fakeEdge`; used by the edge tests only) | 7 | done |
| `tests/Core/Fakes/FakeFormPoster.php` | `internal/fakes/fake_form_poster.go` (`fakes.FormPoster`) | 5 | done |
| `tests/Core/Fakes/FakeGoogleCloud.php` | `edge/fakes_test.go` (`fakeGoogleCloud`; used by the edge tests only) | 7 | done |
| `tests/Core/Fakes/FakeHttpClient.php` | `internal/fakes/fake_http_client.go` (`fakes.HTTPClient`; the edge tests use it too) | 6 | done |
| `tests/Core/Fakes/FakeResolver.php` | `internal/fakes/fake_resolver.go` (`fakes.Resolver`) | 1 | done |
| `tests/Core/Fakes/LogoFiles.php` | `branding/logo_files_test.go` (used by the logo tests only) | 1 | done |
| `tests/Core/Fakes/Pipelines.php` | `pipeline/pipelines_test.go` (`layout`, `entry`, `component`; used by the pipeline tests only so far: `internal/fakes` must not import the stages, whose internal tests import it) | 3 | done |
| `tests/Core/Fakes/ReadCountingRules.php` | `edge/fakes_test.go` (`readCountingRules`; used only by the desired blocklist tests) | 7 | done |
| `tests/Core/Fakes/RecordingDispatcher.php` | `internal/fakes/recording_dispatcher.go` | 1 | done |
| `tests/Core/Fakes/RecordingSender.php` | `internal/fakes/recording_sender.go` (`fakes.RecordingSender`; `internal/fakes` may import `alerts`) | 6 | done |
| `tests/Core/Fakes/ReversingSecretBox.php` | `internal/fakes/reversing_secret_box.go` (`fakes.ReversingSecretBox`) | 8 | done |
| `tests/Core/Fakes/ScriptedEdgeHttp.php` | `edge/fakes_test.go` (`scriptedHTTP`; used by the edge tests only) | 7 | done |
| `tests/Core/Fakes/TestDatabases.php` | `storage/sqlstore/helpers_test.go` (`newDatabase`, `onDB`) over `internal/sqltest` (a test-only driver for the `sqlite3` shell, shared with the panel's SQL stores' tests); MySQL through its scripted driver | 4 | done |
| `tests/Core/Filters/CookieFilterTest.php` | `inspection/filters/cookie_filter_test.go` | 2 | done |
| `tests/Core/Filters/FrequencyFilterTest.php` | `inspection/filters/frequency_filter_test.go` | 2 | done |
| `tests/Core/Filters/MultiSessionFilterTest.php` | `inspection/filters/session_filters_test.go` | 2 | done |
| `tests/Core/Filters/RefererFilterTest.php` | `inspection/filters/session_filters_test.go` | 2 | done |
| `tests/Core/Filters/SessionLimitFilterTest.php` | `inspection/filters/session_filters_test.go` | 2 | done |
| `tests/Core/FirewallTest.php` | `firewall_test.go` | 3 | done |
| `tests/Core/Honeypot/TrapFileTest.php` | `honeypot/trap_file_test.go` | 2 | done |
| `tests/Core/Honeypot/TrapGeneratorTest.php` | `honeypot/trap_generator_test.go` | 2 | done |
| `tests/Core/Honeypot/TrapSetTest.php` | `honeypot/trap_set_test.go` | 2 | done |
| `tests/Core/Http/EdgeRangesTest.php` | `httpx/edge_ranges_test.go` (the edge enum cases in `enums/enums_test.go`) | 2 | done |
| `tests/Core/Http/RequestPathTest.php` | `httpx/request_path_test.go` (and `internal/requestpath/requestpath_test.go`) | 2 | done |
| `tests/Core/Http/VisitorFactoryTest.php` | `httpx/visitor_factory_test.go` | 2 | done |
| `tests/Core/Logs/LogEntryTest.php` | `logs/logs_test.go` | 4 | done |
| `tests/Core/Net/HostnameTest.php` | `ipnet/hostname_test.go` | 1 | done |
| `tests/Core/Net/IpAddressTest.php` | `ipnet/ip_address_test.go` | 1 | done |
| `tests/Core/Net/IpRangeTest.php` | `ipnet/ip_range_test.go` | 1 | done |
| `tests/Core/Net/IpSetTest.php` | `ipnet/ip_set_test.go` | 1 | done |
| `tests/Core/Pipeline/OrderJudgeTest.php` | `pipeline/order_judge_test.go` | 3 | done |
| `tests/Core/Pipeline/PipelineLayoutTest.php` | `pipeline/pipeline_layout_test.go` | 3 | done |
| `tests/Core/Pipeline/PipelineTrialTest.php` | `pipeline/pipeline_trial_test.go` | 3 | done |
| `tests/Core/Pipeline/StageDescriptionTest.php` | `inspection/stage_description_test.go`; the two built-in cases in `inspection/checks/stages_test.go`, their `BuiltinStages` part in `pipeline/pipeline_layout_test.go`, the settings-prefix check in `settings/settings_test.go` (`TestEveryBuiltInStageSettingsPrefixNamesSettings`) | 2 | done |
| `tests/Core/PlainPhpAlertsTest.php` | `plain_go_alerts_test.go` (in-memory stores instead of SQLite; see Deviations) | 6 | done |
| `tests/Core/PlainPhpEdgeTest.php` | `plain_go_edge_test.go` (in-memory rule store instead of SQLite, the example written in Go; see Deviations) | 7 | done |
| `tests/Core/PlainPhpSetupTest.php` | `plain_go_setup_test.go` (in-memory stores instead of SQLite, visitors built from `*http.Request`s; the same flow through the `net/http` middleware in `middleware/middleware_test.go`; see Deviations) | 8 | done |
| `tests/Core/Probes/ProbeCatalogueTest.php` | `probes/probe_catalogue_test.go` | 2 | done |
| `tests/Core/Probes/ProbePatternTest.php` | `probes/probe_pattern_test.go` | 2 | done |
| `tests/Core/Probes/StaticAppRoutesTest.php` | `probes/probe_catalogue_test.go`; the probes-stage case in `inspection/checks/tripwire_rules_test.go` | 2 | done |
| `tests/Core/Queries/DashboardTest.php` | `queries/dashboard_test.go` | 4 | done |
| `tests/Core/ReleaseTest.php` | `release_test.go` ("names the release the changelog lists last" against `shieldon.Version`; "suggests packages for classes that exist" becomes "every package the README and the docs import exists", since a Go module has no `suggest`) | 8 | done |
| `tests/Core/Rules/HeaderRuleTest.php` | `inspection/checks/list_rules_test.go` | 2 | done |
| `tests/Core/Rules/HoneypotRuleTest.php` | `inspection/checks/tripwire_rules_test.go` | 2 | done |
| `tests/Core/Rules/IpRuleTest.php` | `inspection/checks/list_rules_test.go` | 2 | done |
| `tests/Core/Rules/ProbeRuleTest.php` | `inspection/checks/tripwire_rules_test.go` | 2 | done |
| `tests/Core/Rules/RdnsRuleTest.php` | `inspection/checks/list_rules_test.go` | 2 | done |
| `tests/Core/Rules/RequestedBansTest.php` | `rules/requested_bans_test.go`; the "through the firewall" cases in `firewall_requested_bans_test.go` (stage 3) | 2 | done: the `AlertKind::fromEvent()` check runs through `alerts.KindOf` since stage 6 |
| `tests/Core/Rules/RuleListRuleTest.php` | `inspection/checks/rule_list_rule_test.go` | 2 | done |
| `tests/Core/Rules/RuleTest.php` | `rules/rule_test.go` | 2 | done |
| `tests/Core/Rules/TemporaryBansTest.php` | `rules/temporary_bans_test.go` (the Firewall case runs through `shieldon.Firewall` since stage 3) | 2 | done |
| `tests/Core/Rules/TripwireTest.php` | `inspection/checks/tripwire_rules_test.go` | 2 | done |
| `tests/Core/Rules/TrustedBotRuleTest.php` | `inspection/checks/trusted_bot_rule_test.go` | 2 | done |
| `tests/Core/Rules/UserAgentRuleTest.php` | `inspection/checks/list_rules_test.go` | 2 | done |
| `tests/Core/Settings/SettingsTest.php` | `settings/settings_test.go` (Go additions in `settings/go_only_test.go`) | 8 | done |
| `tests/Core/Storage/DatabaseTest.php` | `storage/sqlstore/database_test.go`; the two `Dialect` cases in `enums/enums_test.go` | 4 | done: "requires a connection that throws on errors" has no counterpart (database/sql always returns errors) |
| `tests/Core/Storage/EdgeStateValuesTest.php` | `internal/edgestate/edgestate_test.go`; "builds a record from a result, to the second" in `edge/edge_test.go` | 4 | done |
| `tests/Core/Storage/InMemoryCounterStoreTest.php` | `storage/in_memory_counter_store_internal_test.go`, the contract in `storage/contracts_test.go` | 4 | done |
| `tests/Core/Storage/InMemoryStoresTest.php` | `storage/contracts_test.go` | 4 | done |
| `tests/Core/Storage/PdoStoresTest.php` | `storage/sqlstore/contracts_test.go` (SQLite, and the PostgreSQL statements over SQLite), `mysql_test.go` (MySQL statements on a scripted driver), `faults_test.go` (every driver error) | 4 | done |
| `tests/Core/Storage/SimpleCacheCounterStoreTest.php` | `storage/cachestore/counter_store_test.go` | 4 | done |
| `tests/Core/VisitorTest.php` | `inspection/visitor_test.go` | 2 | done |
| `tests/Pest.php` | none: it binds the Laravel `TestCase` (out of scope) and `require_once`s `tests/Contracts`; Go imports `internal/storetest` instead | 4 | done |

Notes on the checklist:

- Most storage test cases live in `tests/Contracts`, not in
  `tests/Core/Storage`: `tests/Pest.php` loads the five contract files, and
  `InMemoryCounterStoreTest`, `SimpleCacheCounterStoreTest` (counters),
  `InMemoryStoresTest` (rules, logs, settings, edge state) and
  `PdoStoresTest` (all five, per database) call `counterStoreContract()`,
  `ruleRepositoryContract()` and the rest. In Go each suite is a function in
  `internal/storetest` taking a `*testing.T` and a constructor that returns a
  fresh store and the frozen clock it reads; every store's `_test.go` calls
  the suites PHP calls for it. A `tests/Core/Storage/*Test.php` row is done
  only when the suites it pulls in are done as well. `internal/storetest` is
  library code for the coverage gate and is covered by those store tests.

- Test cases about enum methods that sit in later stages' PHP test files are
  ported with the enums, in `enums/enums_test.go`: "quotes identifiers per
  dialect" and "builds an upsert per dialect" (`DatabaseTest`, stage 4),
  "names the edges, Google also as gcp" and "refuses an unknown edge"
  (`EdgeRangesTest`, stage 2), "StageCost::rank orders costs from cheapest
  to dearest" (`CoverageEdgesTest`, stage 8). Those files' rows were
  marked done once the rest of their cases were ported.
- `tests/Core/CoverageEdgesTest.php` covers corner cases of many classes; its
  cases are ported into the test file of each class they exercise, and the
  row is marked done once all of them are.
- `tests/Core/Storage/PdoStoresTest.php` runs against SQLite in PHP (and
  MySQL/PostgreSQL in CI). The stdlib has no SQL driver and the module takes
  no dependencies; stage 4 settled it with a test-only `database/sql/driver`
  that drives the `sqlite3` shell (see "SQL store tests" under Deviations).
  CI installs `sqlite3` before the gates.
- `Settings` (and `Contracts\SecretBox`, `ReversingSecretBox`,
  `SettingsTest`) moved from stage 4 to the stage of the `Actions` (now 6):
  stage 4 ports the stores, logs and queries; `Settings` sits on top of the
  settings stores and comes with the `Actions` that change it.
- `Captcha` moved from stage 6 to stage 5, ahead of `Settings`, the other
  `Events` and the `Actions`, which became stage 6: the porting workflow
  runs the CAPTCHAs fifth, and they need nothing of stage 6 (the CAPTCHA
  drivers read the visitor and the counter store only). `FakeCaptcha` waits
  for `ResolveChallenge` in stage 6, since it exists for that action's
  tests. Stage 5 also moved PHP's `htmlspecialchars(ENT_SUBSTITUTE)`
  decoding from `logs/scrub.go` to `internal/phpstr/scrub.go`
  (`phpstr.Scrub`), so the CAPTCHA markup escapes invalid UTF-8 exactly as
  the logs do.
- `Alerts` moved from stage 7 to stage 6, ported first within it: the
  porting workflow runs the alerts sixth, and of the stage 6 classes they
  need only the ban events (`IpBanned`, `BanEscalated`), which came in stage
  3. `PlainPhpAlertsTest` (planned for stage 8) came with them; it stood in
  for the `BanIp` action until stage 8, and calls `actions.BanIP` since.
  `Settings`, the other `Events` and the `Actions` were finished in stage
  8.
- The edge values the edge state stores name (`EdgeEntry`, `EdgeSyncResult`,
  `EdgeSyncRecord`, `Contracts\EdgeStateRepository`) were ported in stage 4,
  ahead of the rest of `Edge` (stage 7).
- `PlainPhpEdgeTest` (planned for stage 8) came with `Edge` in stage 7, as
  `PlainPhpAlertsTest` came with `Alerts`: it needs nothing of stage 8.
- The edge test doubles other than `FakeCloudflare` live in
  `edge/fakes_test.go`, not `internal/fakes`: only the edge tests use them,
  and `internal/fakes` is library code under the coverage gate.
  `FakeCloudflare` is shared with `plain_go_edge_test.go`, so it is
  `fakes.Cloudflare`.

## Deviations from PHP

Intentional differences, kept up to date as stages land.

| Area | PHP | Go | Why |
| --- | --- | --- | --- |
| Package metadata | `composer.json` (name, license, authors, homepage) | `go.mod` module path, `LICENSE`, `README.md` (name shieldon, MIT, Terry Lin, homepage <https://github.com/terrylinooo/shieldon>) | Go modules have no manifest for metadata |
| Version | `Firewall::VERSION = '3.0.0'`, checked against the last released `CHANGELOG.md` heading by `tests/Core/ReleaseTest.php` | `shieldon.Version` (`1.0.0`, the first release, not tagged yet) is the port's own semver, not the PHP version; `release_test.go` checks it against this repository's `CHANGELOG.md` | the port releases on its own schedule |
| User-Agent | `Psr18FormPoster`, `Psr18WebhookPoster` and `Psr18EdgeHttp` set no User-Agent; the PSR-18 client's default is sent | `shieldon.UserAgent()` (`shieldon.go/<version>`) is the placeholder that gives the stage 0 coverage gate a statement to measure. Decided in stage 5 for `captcha.HTTPFormPoster`: it sets no User-Agent either, so the `contracts.HTTPClient`'s default is sent (`Go-http-client/1.1` for an `*http.Client`), as in PHP; `alerts.HTTPWebhookPoster` follows it in stage 6 (no User-Agent), `Psr18EdgeHttp` in stage 7 | both are "the client's default"; a named agent would be a visible difference the provider's logs show, with nothing gained for the visitor |
| Package names | `Shieldon\Core\Net`, `Http`, `Inspection\Rules` | `ipnet`, `httpx`, `inspection/checks` | avoid shadowing stdlib `net`, `net/http`, and a second `rules` package |
| Contracts location | all interfaces in `Shieldon\Core\Contracts` | interfaces that name module types live with those types | Go forbids import cycles |
| Architecture rules | `strict_types`, `final`, `readonly`, invokable actions | not applicable | no Go equivalent |
| Error messages | exception messages are sentences ("Not a base32 string.") | kept verbatim; `staticcheck.conf` turns off ST1005 (lower-case, unpunctuated error strings) for that reason | users and tests see the PHP text |
| Errors as values | `InvalidArgumentException` from `IpRange::parse`, `IpSet::from`, `IpAddress::assertIpv6Prefix`, `Permissions::of`, `Base32::decode`, `CachedResolver::__construct`; `InvalidLogo` | errors wrapping `ipnet.ErrInvalidRange`, `ipnet.ErrInvalidListEntry`, `ipnet.ErrInvalidIPv6Prefix`, `access.ErrInvalidPermission`, `auth.ErrNotBase32`, `dns.ErrInvalidTTL`; `*branding.InvalidLogoError` (with `Problem`), `*enums.UnknownTrustedEdgeError` (with `Name`) for `TrustedEdge::fromName`. The message is the PHP sentence; see "Errors and exceptions" | Go reports failures as values; `errors.Is` / `errors.As` replace `catch` |
| Mixed-typed input | `IpSet::from(iterable<mixed>)`, `Permissions::of/lenient(iterable<mixed>)` reject or drop non-strings | `ipnet.NewIPSet([]string)` and `access.Of(...string)` take strings; `ipnet.IPSetFromValues([]any)` and `access.LenientValues([]any)` take decoded values with the PHP behaviour: entries are checked and parsed one by one in list order, so the first bad entry decides the error (`["bad", 5]` is the range error), and a non-string names its type like `get_debug_type()` ("IP lists must contain strings, int given."). PHP's `json_decode()` keeps `1` an int and `1.0` a float; decode with `json.Decoder.UseNumber` for exactly that (a `json.Number` is an int when it parses as an int64), otherwise an integral `float64` is reported as an int | Go is typed; the `[]any` forms serve decoded settings |
| Default arguments | `clientKey($ip, $ipv6Prefix = 64)`, `RecoveryCodes::generate($count = 10)`, `Logo::fromBytes($bytes, $max = MAX_BYTES)`, `Role::grant(?Permissions $chosen = null)`, `new FrozenClock(0)`, `new CachedResolver(..., ttl: 3600, prefix: ..., negativeTtl: 300)` | `ipnet.DefaultIPv6Prefix`, `auth.RecoveryCodeCount`, `branding.ParseLogo` / `ParseLogoLimit`, `access.Grant(role, nil)`, `clock.NewFrozenAt(0)`, functional options `dns.WithTTL`, `WithNegativeTTL`, `WithPrefix` | Go has no default arguments; an explicit 0 TTL is still refused |
| IPv6 text form | `inet_ntop()`, whose output for IPv4-compatible addresses depends on the C library (glibc writes `::1.2.3.4`, musl `::102:304`) | `netip.Addr.String()`, RFC 5952 (`::102:304`); IPv4-mapped addresses print as `::ffff:1.2.3.4` in both | one answer on every platform; validation itself was checked equal against PHP 8.4 (`filter_var` + `inet_pton`) on edge cases |
| Clock | `FrozenClock::set(DateTimeImmutable\|int)`, `advance(int $seconds)`; times keep their time zone | `Set(time.Time)`, `SetUnix(int64)`, `Advance(time.Duration)`; `clock.At` / `Truncate` return UTC; PHP `null` times are the zero `time.Time` (`clock.Nullable`) | idiomatic Go time API |
| Contracts | `HostnameResolver` never throws; `FormPoster::post` returns `null` on failure; `SettingsRepository::get($key, $default)` and `all()` sorted by key; PSR-16 values are any PHP value | every I/O method takes `ctx` and returns an error. A resolver returns an error only when ctx is done or its cache fails (a failed lookup is still "no record"); `FormPoster.Post` returns an error instead of null; `SettingsRepository.Get` returns a found flag, `All` a map (callers sort); `contracts.Cache` stores `[]byte` | Go I/O conventions; the cache backend chooses no encoding |
| `SystemResolver` | `gethostbyaddr()` and `dns_get_record(DNS_A \| DNS_AAAA)`, replaceable by callables returning PHP's record arrays; warnings silenced around the lookup | `net.DefaultResolver.LookupAddr` (first name) and `LookupIPAddr` (which also reads the hosts file), replaceable with `dns.WithReverse` / `WithForward` returning plain strings. The PHP test about silencing warnings becomes "reports only a done context as an error" | Go lookups return errors, not warnings |
| `CachedResolver` | answers stored as PHP values; a cache exception propagates | answers stored as JSON (a string, or a list of strings); a corrupt entry is a miss (for a PTR key, anything but a JSON string, `null` included, as PHP's `is_string()`); an inner resolver error (a done ctx) is returned and not cached; a cache error is returned | `contracts.Cache` holds bytes; a cancelled request must not cache "no record" |
| `EventDispatcher` | listeners per class name, matched with `instanceof` (subclasses and interfaces); several maps; `dispatch()` returns the event; a listener's exception propagates | `dispatch.On[T](fn)` listeners matched by Go type (a concrete type, or any type implementing an interface `T`). Events are dispatched by pointer, so listeners register the pointer type (`On(func(ctx, e *events.CountersReset) error)`); `On[events.CountersReset]` compiles but never fires, which `On`'s docs and `ExampleOn` spell out; one list (concatenate the alerts' and yours); `Dispatch(ctx, event) error`, the first listener error stops the dispatch; ordering rules unchanged | Go has no classes; errors are values |
| Enum behaviour that names other packages | `Role::preset()`, `Role::grant()`, `AlertKind::fromEvent()`, `Dialect::of(PDO)` | `access.Preset`, `access.Grant`; `fromEvent` is `alerts.KindOf` (stage 6); `of` is replaced by the dialect argument of `sqlstore.NewDatabase` | `enums` must stay a leaf |
| Auth API | static methods of `Totp`, `Base32`, `RecoveryCodes`; `verify()` returns `?int`; `redeem()` returns `?list` | `auth.TOTPSecret`, `TOTPStep`, `TOTPAt`, `TOTPCode`, `VerifyTOTP(secret, code, unix, lastStep *int64) (step, ok, err)`, `TOTPURI`, `EncodeBase32`, `DecodeBase32`, `GenerateRecoveryCodes`, `HashRecoveryCode(s)`, `RedeemRecoveryCode(hashes, code) ([]string, bool)`. Codes, hashes, alphabets and comparisons (constant time) are the same; random characters are drawn by rejection sampling over `crypto/rand` bytes instead of `random_int` | Go naming; same CSPRNG guarantees |
| Case folding and trimming | `strtolower`, `strtoupper` and PCRE `/i` fold ASCII letters only; `trim()` strips only `" \t\n\r\0\x0B"` | the port folds ASCII only and trims that set only, everywhere (`internal/phpstr.Lower` / `Upper` / `Trim`, used by `ipnet`, `auth`, `enums.TrustedEdgeFromName`, `inspection`, `httpx` (the request method) and the stage 2 checks): `strings.ToLower` would turn the Kelvin sign into "k", `strings.ToUpper` the dotless "ı" into "I", and `strings.TrimSpace` would strip U+00A0, U+0085 and `\f` but keep NUL; the logo's unsafe-SVG patterns run on an ASCII-lower-cased copy instead of RE2's Unicode `(?i)` | parity |
| `Logo` | `getimagesizefromstring()` (header readers in `ext/standard`) and PCRE look-aheads | header readers for PNG, JPEG and WebP ported from PHP's `ext/standard/image.c` (checked against PHP 8.4 on crafted headers in `branding/raster_test.go`); the look-aheads `<!(?!--\|\[CDATA\[)` and `<\?(?!xml\s)` are code (`hasDeclaration`, `hasProcessingInstruction`); `\s` is spelled `[\t\n\v\f\r ]`, PCRE's ASCII set | the stdlib has no WebP decoder and RE2 has no look-around |
| Package moves (stage 2) | `Inspection\Tripwire`; `Http\RequestPath`; `Components\Glob`; `Inspection\Filters\Window` (internal); `Actions\BanIp::MAX_SECONDS`; the verdict context keys (`retry_after`, `stored_rule`, ...) as strings | `inspection/checks.Tripwire` (it names `TrustedBot`); `internal/requestpath`, re-exported as `httpx.RoutedPath` / `NormalizePath` (`inspection.Visitor` needs it and `httpx` imports `inspection`); `internal/glob` (shared by `probes` and the stage 3 `components`); exported `filters.Window` (`checks.TrustedBotRule` counts lookups with it); `inspection.MaxBanSeconds`; `inspection.Context*` constants | Go forbids import cycles; a Go package sees only exported names of another |
| Settings structs | named and default arguments (`new ProbeRule($catalogue, banSeconds: 3600, crawlers: [...])`), `?int` for "none" or "for good" | a `XConfig` struct with `DefaultXConfig()` holding PHP's defaults (`FrequencyConfig`, `CookieConfig`, `ProbeConfig`, `HoneypotConfig`, `TrustedBotConfig`, ...). A nullable int is a pointer (`nil` = PHP `null`): `BanSeconds *int64` (nil for good), `LookupsTotal *int`, the frequency limits; `httpx.NewVisitorFactory(proxies, WithForwardedHeader(...), WithTrailingHops(...))` | Go has no named or default arguments |
| Null strings and times | `?string` (`ProxyRanges::$problem`, `$edited`, `Visitor::$sessionId`), `?DateTimeImmutable` | `""` and the zero `time.Time` mean `null` | idiomatic zero values; no PHP case tells `""` from `null` there |
| Values PHP checks at run time | "not a TrustedBot", "a pattern that is not a string", "non-string required name", `REMOTE_ADDR` not a string, `new IpRule(deny: generator())` | the Go types allow only the right values, so those test cases have no Go counterpart; each is named in a comment where its neighbours are ported | Go is statically typed |
| Errors from the stages | `inspect()` returns `?Verdict`; a store or resolver failure throws | `Inspect(ctx, visitor) (*Verdict, error)`: a counter store, rule repository or resolver error stops the stage and is returned; `TrustedBotRule.IsVerified(ctx, ip) (bool, error)` likewise | Go I/O conventions |
| `RuleRepository` | methods without ctx; `list(?RuleType)` | every method takes ctx and returns an error; `List` takes `""` for any type | Go I/O conventions |
| `HeaderRule` deny list | `array<string, string\|list<string>>` keyed by header name | `[]checks.HeaderFragments{Name, Fragments}`: a name given twice (in any letter case) keeps its first place and its last fragments, as a PHP array key does | Go maps are unordered and PHP's order decides which header is reported |
| `HoneypotRule` traps | `TrapSet\|TrapFile` union type | interface `checks.TrapSource { Load() *honeypot.TrapSet }`, met by both (`TrapSet.Load` returns itself) | Go has no union types |
| `TrapFile` | `stat()` cache cleared, file read when its inode, size, mtime or ctime change; `file_put_contents` + `rename` | same cache key (`os.SameFile`, size, mtime, and the change time from `syscall.Stat_t` on Linux and macOS, 0 elsewhere, so other systems notice size and mtime changes only); written through `internal/atomicfile` (a temporary `.shieldon-honeypot-*` file renamed into place, mode 0640). Local file I/O takes no ctx. | the file is local and small |
| Trap file JSON | `json_decode(..., MAX_DEPTH, JSON_THROW_ON_ERROR)` messages ("Syntax error", "Maximum stack depth exceeded"); `generated_at` read by `new DateTimeImmutable` after a pattern check | the same two messages (any decode error or trailing data is "Syntax error"; nesting is counted as PHP counts it, so depth 8 passes and 9 fails); `generated_at` must parse as RFC 3339 with an offset (`time.RFC3339Nano`), which refuses what PHP's pattern refuses (relative words, a date alone, no offset); written with `time.RFC3339`'s `+00:00` form, four-space indent, no escaped slashes, a trailing newline, as `toJson()` | `encoding/json` reports other messages; Go has no `DateTimeImmutable` parser |
| `TrapGenerator` randomness | `Random\Randomizer` (seedable with `Mt19937` in tests) | `NewTrapGenerator(io.Reader)`; nil is `crypto/rand`. Picks and shuffles draw by rejection sampling over the reader's bytes; tests seed `math/rand/v2.ChaCha8`, so a seed gives the same set every run, but not PHP's set. A failing reader returns its error | CSPRNG by default; Go has no Mt19937 |
| `ProbePattern` syntax | PCRE with a look-ahead `(?=.{2,200}\z)` | an RE2 pattern plus a length check (2 to 200) in code | RE2 has no look-around |
| `DefaultCatalogue` | PHP constant arrays | `probes/default_catalogue.go`, generated from the PHP file (same groups, patterns and order); `DefaultGroups()` returns a fresh copy | Go has no constant slices |
| Edge range files | a refreshed list is a PHP file returning an array (`<edge>.php`, read with `include`); `EdgeRanges::export()` writes PHP | a refreshed list is JSON (`<edge>.json`, `httpx.EdgeRangesData`, four-space indent); `LoadEdgeRanges`, `WriteEdgeRanges` (atomic, mode 0640, through `internal/atomicfile`), `ExportEdgeRanges(ranges, updated, source)` (no edge argument: PHP uses it only for the comment heading the PHP file, and JSON has no comments), `EdgeRangesToData` / `EdgeRangesFromData` (which also takes the map a store decodes from JSON). The shipped ranges are Go data (see Types) | Go cannot `include` a PHP file |
| `VisitorFactory` input | `fromServerParams(array $server)`, `fromGlobals()` (`$_SERVER`), `fromServerRequest(PSR-7)`; `clientIpFrom($remote, $headers)` | `Build(httpx.Request{Method, Target, RemoteAddr, Header, SessionID})` and `FromRequest(*http.Request, sessionID)` (the `Host` header, which net/http moves to `r.Host`, is put back); `RemoteAddr` may carry a port; `ClientIPFrom(remote, headers)` takes lower-case names. `fromGlobals` has no Go counterpart: its test builds from a `net/http` request instead | Go servers hand over an `*http.Request`, not a parameter array |
| Plain stage ids | `StageDescription::forClass()`: the class name (`App\Firewall\GeoRule`), short name after the last `\` | `inspection.ForType(TypeName(stage))`: the Go type's import path and name (`example.com/app/firewall.GeoRule`); `ShortName` cuts after the last `\`, `/` or `.`. Neither `ForType` nor a `DescribedStage`'s `Describe()` validates (PHP checks in the constructor): a generic or anonymous type name, or an id over 191 characters, falls outside the id pattern, so the stage 3 pipeline and order judge must pass every description through `NewStageDescription` and reject what fails | Go types are named by import path; a struct literal cannot validate itself |
| Request path of a target not starting with "/" | `parse_url($path, PHP_URL_PATH)`, `/` when it fails or gives none | `internal/phpurl` ports `php_url_parse_ex2()` of `ext/standard/url.c` step by step, without `net/url`, so every target reads as PHP reads it, malformed ones included (`http:///p` fails and gives `/`, `http://h:8x/p` is port 8 and gives `/p`, `1h:x` has the scheme `1h`, control characters in the path become `_`); checked against PHP 8.2 and 8.4 on some 90,000 generated URLs. The path is kept byte for byte (`http://h/.env%zz` gives `/.env%zz`), never decoded or re-escaped. The AWS signer's `parse_url()` and the alerts' redaction (`AlertFailed::secrets()`) read URLs through it too | `net/url` rejects bad percent-escapes that PHP keeps and reads ports, authorities and schemes differently, and probes must see the path asked for |
| Webhook URL check | `WebhookUrl::assertHttps()` reads the URL with `parse_url()` | `assertHTTPS` reads it with `net/url`, which `net/http` sends it with: a URL `parse_url()` accepts but `net/url` refuses (`https://h:8x/`, a control character) is refused as "must be an https URL." when the sender is built, not left to fail on every alert | the check is there so that the URL can be posted to; Go posts with `net/url`'s reading |
| Header names differing only in case | `array_change_key_case`: the later in insertion order wins (`VisitorFactory` joins repeated headers first) | `inspection.NewVisitor` (and `httpx.Build` joining them) walks names in sorted order: the one that sorts last wins, and `Build` joins values in that order | Go maps have no insertion order; sorting keeps it deterministic |
| Trap file `traps` and `generated_at` | `array_is_list()` after `json_decode(assoc)`: an object keyed `"0"` .. `"n-1"` in order counts as a list; any date `DateTimeImmutable` parses, including `0001-01-01T00:00:00Z` | only a JSON array, or an empty object, is a list; `0001-01-01T00:00:00Z` is refused, since the zero `time.Time` means "no time" | a decoded Go map loses key order, so the PHP rule cannot be checked; neither form is written by Shieldon or the Vite plugin |
| `Translation` fallback | `$translation['name'] ?? $this->name`: only a missing (null) field falls back | an empty string falls back too | Go strings have no null; an empty name or description is never meant |
| `TrapGenerator::generate()` time | `new DateTimeImmutable` when no time is given | `Generate(..., now)` uses `time.Now()` when `now` is zero, not an injected `contracts.Clock`; callers that need a fixed time pass it | the generator is a CLI and panel helper, not on the request path; passing `now` keeps it testable without a clock field |
| `TemporaryBans` expiry | `$now->modify('+N seconds')`, no upper bound on N | the expiry is computed in Unix seconds, so bans longer than a `time.Duration` (about 292 years) work; an expiry beyond `int64` seconds returns `ErrInvalidArgument` from `Ban` and stores nothing | PHP integers overflow to floats there; Go returns the error instead of storing a broken rule |
| In-memory counter store | sweeps expired keys every 1000 writes | same; `NewInMemoryCounterStore(nil)` uses `clock.System`; safe for concurrent use (a mutex) | a Go server shares one store across goroutines |
| `RequestedBans` | `new RequestedBans($rules, $clock, ?CounterStore $counters = null, ...)` | `NewRequestedBans(rules, clock, counters, ipv6Prefix)`, `counters` may be nil (then a ban that waits for more requests is stored at the first, as in PHP) | Go has no default arguments |
| Stage 3 order | `Firewall` and its events were planned with the actions (now stage 6) | `Firewall`, `IPBanned`, `BanEscalated` and `VisitorBlocked` came in stage 3, with the pipeline they run; the other events stay with the actions in stage 6 | the stage plan was set by the porting workflow; nothing in them needs stages 4 to 6 |
| `Firewall` | `new Firewall($pipeline, ?$events, ?$temporaryBans, $clock = new SystemClock, ?$requestedBans)`; `inspect()` / `inspectWith()` return a `Verdict`; a listener's or a store's exception propagates | `NewFirewall(pipeline, WithEvents(d), WithTemporaryBans(b), WithClock(c), WithRequestedBans(b))`; `Inspect(ctx, visitor)` and `InspectWith(ctx, stage, visitor, previous)` return `(*Verdict, error)`: an error from a stage, a store or a listener stops it and is returned with a nil verdict. A nil `previous`, which PHP's types rule out, is refused with `ErrNoPreviousVerdict` (wraps `inspection.ErrInvalidArgument`), the stage never run. The events go out by pointer (`*events.IPBanned`, ...). `BanEscalated` is dispatched only when the escalation count in the context is an `int`, as PHP's `is_int()` | Go has no default arguments; errors are values |
| `Firewall::VERSION` | a constant of the `Firewall` class | `shieldon.Version` (package level), see "Version" above | Go constants are not members of a type |
| `Component` id and construction | `new Component(?int $id, ...)`, `Component::fromArray(array $data, ?int $id = null)`; `stageId()` / `describe()` throw `LogicException` without an id | `NewComponent(name, description, match, action, conditions)` and `FromValues(map[string]any)` build a component without an id; `WithID(id)` gives it one and refuses an id below one ("A component id is a positive number."). `ID()` is 0 for none. `StageID()` and `Describe()` return an error wrapping `ErrNoStageID` (`components: no stage id`) whose message is PHP's ("A component has no stage id before it is stored.") without an id. `NewComponent` also refuses a match or an action outside the enums, which PHP's types rule out | Go has no nullable ints or default arguments; a Go caller can pass any string as an enum |
| Component input and stored form | `fromArray(array)` reads decoded PHP values; `toArray()` returns an array | `FromValues(map[string]any)` / `ConditionFromValues` read `json.Unmarshal` output: a JSON number is a `float64`, so "a name that is not text" is any non-string; a list must be a `[]any` (a PHP list), anything else in `conditions` is "not a list"; an element that is not an object reads as an empty one, as PHP's `is_array()` fallback does. `Definition()` / `Data()` return structs whose JSON has the keys, key order and values of PHP's `toArray()` (`header` is `null` for a field other than a header). The bytes are not PHP's: `json.Marshal` escapes `<`, `>` and `&` (PHP's default `json_encode` escapes `/` instead). The Laravel store encodes conditions with `JSON_UNESCAPED_SLASHES \| JSON_UNESCAPED_UNICODE`; a `json.Encoder` with `SetEscapeHTML(false)` gives those bytes (plus a trailing newline), which is what a store or a version hash that must equal PHP's has to use (`TestStoredJSONMatchesPHPOnlyWithoutHTMLEscaping`) | Go is typed; the JSON is the stored schema |
| `Condition` header | `?string $header`: `null` for none; `fromArray()` turns `""` into `null`; the constructor refuses `""` on a non-header field | `""` means none everywhere, so `NewCondition(path, ..., header: "")` is accepted where PHP's constructor would refuse an explicit `""` | Go strings have no null; `fromArray()`, the way stored data comes in, already treats `""` as `null` |
| Pipeline stages by type | `BuiltinStages::CLASSES` (class strings), `isBuiltin(class)`; `PipelineEntry::$class` | `BuiltinStages()` returns nil pointers of the stage types (their `Describe` needs no receiver), `IsBuiltin(typeName)` compares `inspection.TypeName`; `Entry.TypeName`. The id constants are `IDIP`, `IDRuleList`, ... | Go has no class strings |
| `PipelineEntry` / `PipelineLayout` checks | `StageDescription`'s constructor validates every description | `Arrange` passes every entry's description through `inspection.NewStageDescription` and returns its error (see "Plain stage ids"), keeping the normalized description; `Arrange` returns `(*Layout, error)`. So one configured app stage whose Go type name is not a valid id (generic, or over 191 characters) fails the whole layout, and with it the Rule components page; in PHP a class name always fits. It is not left out instead, because the layout decides which stages run and a configured stage must not drop silently. The stage 6 `ArrangePipeline` action must report this error, naming the configuration, rather than a blank page | a Go struct literal cannot validate itself |
| Stored order null or empty | `layout(..., ?array $order, array $enabled, array $disabled)` (named arguments); `null` means none stored | `Arrange(configured, builtins, components, Stored{Order, Enabled, Disabled})`: `Stored.Order` nil means none stored; an empty non-nil slice is a stored (empty) order, as PHP's `[]`. The zero `Stored` is nothing stored | Go has no named arguments, and three positional `[]string` swap silently; Go slices tell nil from empty only by convention, documented on `Stored` |
| `rearranged(list<mixed>, list<mixed>)` | refuses an order or a switch list holding a non-string | `Rearranged([]string, []string)`; the PHP cases "not a string" and "a switch that is not a string" have no Go counterpart (named in a comment in the test) | Go is typed |
| Layout results | `overrides()` returns `['enabled' => [...], 'disabled' => [...]]`; `toSettings()` returns `['values' => [...], 'forget' => [...]]`; `find()` returns `?PipelineEntry` | `Overrides{Enabled, Disabled}` (empty, not nil, slices), `Settings{Values map[string][]string, Forget []string}` (keys `SettingOrder`, `SettingEnabled`, `SettingDisabled`; `Forget` in that order), `Find(id) (Entry, bool)` | idiomatic Go; a settings store takes the values by key, so a map loses nothing |
| `OrderJudge` | a stateless class, `(new OrderJudge)->judge($layout, $temporaryBans = false)` | a function, `pipeline.Judge(layout, temporaryBans)`; the findings are an empty (not nil) slice when there are none; `OrderFinding.Stage` / `Other` are `""` for PHP `null` | Go has no need of a type without state |
| `PipelineTrial` | `new PipelineTrial(Closure(PipelineEntry): Stage)`; `run()` returns an array | `NewTrial(func(Entry) (inspection.Stage, error))`; `Run(ctx, layout, visitor) (TrialResult, error)`, where an error from the builder or a stage stops the run; `TrialResult.Stage` is `""` when every stage passed | stage constructors and stages return errors in Go |
| Glob timing test | "stays fast on a long path whatever the pattern": 100 matches in under a second | the same matches, allowed five seconds | the gate runs the tests under `-race`, which slows Go several times over |
| Logs | `new LogEntry(ip, action, reason, occurredAt, detail: ..., method: 'GET', path: '/', userAgent: '', id: null)`; nullable `reason`, `detail`, `id` | `logs.NewEntry(ip, action, reason, at, WithDetail, WithMethod, WithPath, WithUserAgent, WithEntryID)` with the PHP defaults; `""` for a null reason or detail, `ID() int64` 0 for none; `logs.FromVerdict`; `NewQuery(ForIP, ForAction, ForReason, Since, Until, Limit, Offset)` returns an error wrapping `logs.ErrInvalidArgument` with the PHP message | Go has no named arguments or null strings |
| Invalid UTF-8 in logs | `htmlspecialchars(..., ENT_SUBSTITUTE)` decoding: one U+FFFD per ill-formed sequence, by PHP's own widths | `internal/phpstr/scrub.go` (`phpstr.Scrub`) ports PHP's `php_next_utf8_char` widths, not Go's `strings.ToValidUTF8` (one U+FFFD per run); checked byte for byte against PHP 8.4 on the edge cases in `logs_test.go` | the stored text must match PHP's |
| Paging | `Storage\Paging` | `internal/paging` (the checks and messages), wrapped by `storage.CheckPaging` and `storage.MaxLimit` | `logs` validates its queries and cannot import `storage` |
| Early edge port | `Edge\EdgeSyncResult` with `excluded` as `array<string,int>` and `held` as `?list<string>`; `EdgeSyncRecord::held` `?int` | `edge.SyncResult` / `edge.SyncRecord` structs with exported fields; `Excluded []edge.ExclusionCount{Why, Count}` in PHP's order (sorted by reason when read back); `SyncResult.Held` nil when unknown, `SyncRecord.Held *int`; `Contracts\EdgeStateRepository` is `edge.StateRepository`; `EdgeStateValues` is `internal/edgestate` | Go maps have no order; the stores need these before stage 7 |
| Settings JSON | `json_encode` / `json_decode(..., true, 32)` of any PHP value | `storage.EncodeSettings` writes PHP's bytes (PHP's flags `JSON_PRESERVE_ZERO_FRACTION`, `JSON_UNESCAPED_SLASHES`, `JSON_UNESCAPED_UNICODE`: `1.0` for an integral float, `1.0e+25`, `\u2028`/`\u2029` still escaped; maps sorted by key) from Go values via reflection, and refuses what PHP refuses with PHP's messages; `storage.DecodeSetting` gives integers as `int`, other numbers as `float64`, arrays as `[]any`, objects as `map[string]any`, and `nil` for invalid JSON or nesting past 32 | a stored value written by either port reads back the same in the other |
| SimpleCache counter store | PSR-16 values are PHP arrays; one store per process with no locking (the cache's own atomicity) | `cachestore.NewCounterStore(cache, clock, WithPrefix)`: keys are prefix + kind + `.` + SHA-256 hex cut to 40 characters, as in PHP; values are JSON (`[value, expiresAt]`, pool `[[hash, seenAt], ...]`); each `CounterStore` serialises its own read-modify-write with a per-store lock (stores sharing a cache are not serialised against each other, so share one store per cache and prefix in a process) and gives up when ctx is done | `contracts.Cache` stores bytes; Go handlers run concurrently in one process |
| File store | none (PHP uses a PSR-16 file cache) | `storage/filecache`: a `contracts.Cache` in a directory (0700), one file per key (SHA-256 name, 0600, written atomically), expiry in an 8-byte header, `Prune(ctx)` for a job; put a `cachestore.CounterStore` on top; an expired entry is moved aside (an atomic rename), read again and deleted only if still expired, so a fresh entry another process renamed into place after the read is linked back, not lost (the newest entry wins) | the port ships no PSR-16 ecosystem, and the spec asks for a file store |
| SQL store construction | `new Database(PDO $pdo, string $prefix)`; `Dialect::of($pdo)` reads the driver; the "unsupported driver" message names the PDO driver; the connection must use `ERRMODE_EXCEPTION` | `sqlstore.NewDatabase(*sql.DB, enums.Dialect, prefix)`: the caller names the dialect (`database/sql` cannot tell); the message reads `The "x" SQL dialect is not supported; use mysql, pgsql or sqlite.`; `database/sql` always returns errors, so the PHP error-mode check has no counterpart | a `*sql.DB` does not say which database it reaches |
| SQL execution | `?` placeholders on every PDO driver; `$pdo->inTransaction()` tells whether to join the caller's transaction; MySQL's `LAST_INSERT_ID()` read on the same PDO connection | `?` is rewritten to `$n` for PostgreSQL (outside quoted text); the caller's transaction is passed explicitly with `db.WithTx(tx)`; MySQL's upsert and `LAST_INSERT_ID()` run on one pinned `*sql.Conn` (or in the caller's transaction); a stored row with an unknown enum or an invalid address is an error wrapping `sqlstore.ErrCorruptRow` (PHP throws `ValueError`) | `database/sql` pools connections and passes placeholders through as given |
| SQL store tests | Pest runs `PdoStoresTest` on SQLite (and MySQL/PostgreSQL when their DSNs are set) | `storage/sqlstore` tests run every contract suite on SQLite and on the PostgreSQL statements over SQLite (its upserts, `RETURNING` and `$n` placeholders are SQLite's), through a test-only `database/sql` driver for the `sqlite3` shell (`internal/sqltest`); the MySQL-only statements (`LAST_INSERT_ID`, `information_schema`) are checked as text on a scripted driver; a fault-injecting driver fails every driver call in turn to cover each error path; the PostgreSQL and MySQL schemas are checked against PHP's text. The firewall's stores run against no real MySQL or PostgreSQL server yet; the panel's SQL stores do, by hand: `scripts/sql-databases.sh` copies the module, adds go-sql-driver/mysql and pgx to the copy's `go.mod` and runs the panel's SQL tests there when `SHIELDON_TEST_MYSQL_DSN` / `SHIELDON_TEST_PGSQL_DSN` are set (no CI job) | the module takes no dependencies (no SQL driver) and the gate needs no database server; `sqlite3` is installed in CI |
| Store suites | `counterStoreContract()` includes "backs AlertThrottle"; `ruleRepositoryContract()` uses `DesiredBlocklist::pushes` | the AlertThrottle case came with `alerts.Throttle` (stage 6), so `internal/storetest` imports `alerts` (when the suite is promoted to `storage/storetest`, that case moves into `alerts`' own tests, driven by a store factory, so the exported suite does not depend on `alerts`); the `pushes` predicate is inlined in `storetest.RuleRepository` until `DesiredBlocklist` is ported | those classes belong to stage 7 |
| SQLite "built in" | `pdo_sqlite` ships with PHP, so SQLite works with no extra package | SQLite is supported as a dialect (`enums.DialectSQLite`: its SQL, schema and upserts), but the module ships no SQLite engine or driver for it, nor for MySQL or PostgreSQL: the caller imports any `database/sql` driver (for SQLite `modernc.org/sqlite` or `github.com/mattn/go-sqlite3`) and passes the `*sql.DB` to `sqlstore.NewDatabase`. The tests use a test-only driver over the `sqlite3` shell | the stage asked for "SQLite built in", which gives way to the zero-dependency rule: the standard library has no SQLite engine |
| Values PHP's types forbid | `LogEntry`, `LogQuery` and `Rule` take `Action`, `Reason` and `RuleType` enums, and every value is built by its constructor, so no store ever holds an unknown action, reason or type | `logs.NewEntry` refuses an action that is not one of `enums.Actions` and a reason that is neither `""` nor one of `enums.Reasons`; `logs.NewQuery` refuses an action or reason filter that is not `""` or one of them (a typo would match nothing); `rules.NewRule` refuses an unknown rule type or reason; every log and rule repository refuses the zero `logs.Entry` / `rules.Rule` (`Entry.IsZero`, `Rule.IsZero`) with `storage.ErrInvalidArgument` ("A log entry must be built with logs.NewEntry." / "A rule must be built with rules.NewRule."), with a case in the shared suites | Go typed strings and zero structs can hold values PHP cannot; stored, such a row would make every read of its page fail with `sqlstore.ErrCorruptRow` |
| Pool members | `Pool::touch()` keeps members as PHP array keys, so none repeats | `storage.TouchPool` keeps a member listed twice (only a corrupt stored entry can) once, where it first appears among the live members | positions then match PHP's |
| Store helpers and errors | `Storage\Paging`, `Storage\Pool`, `InvalidArgumentException` | `storage` exports only what a store of one's own (Redis, a framework cache) needs to keep PHP's semantics: `CheckPaging` / `MaxLimit`, `TouchPool` / `PoolMember`, `EncodeSettings` / `DecodeSetting` / `CheckSettingKey` / `MaxSettingDepth`, and the sentinel `ErrInvalidArgument`. The error constructor and the TTL check the module's stores share live in `internal/storeerr` (`storage.ErrInvalidArgument` is `storeerr.ErrInvalidArgument`) | a printf-style error constructor is not API worth freezing under semver |
| Shared store suites | `tests/Contracts/*.php`, loaded by `tests/Pest.php`; any package's tests can call them | `internal/storetest`, so only this module's stores run them for now. Decision: they stay internal while their signatures still change (the `DesiredBlocklist` predicate comes in stage 7; the AlertThrottle case came in stage 6) and are promoted to an exported `storage/storetest` before 1.0, so third-party stores can run `storetest.CounterStore(t, ...)` and the rest | an exported suite is API; freezing it before stage 7 would mean a breaking change |
| `Dashboard` clock | `new Dashboard($rules, $logs, Clock $clock, $days = 7)`: the clock is required and typed, so it cannot be null | `queries.NewDashboard(rules, logs, clock, days)`; a nil clock is `clock.System`, as in the stores, instead of a panic in `Stats` | a nil interface is the Go value PHP's type forbids |
| CAPTCHA calls | `CaptchaInterface::form(Visitor, FormOptions): string`, `verify(Visitor, array $input): bool`, every error a plain `false` | `captcha.Captcha`: `Form(ctx, visitor, options) (string, error)` and `Verify(ctx, visitor, url.Values) (bool, error)`. A store, background file or browser script that fails is an error (from `Form`, or with `false` from `Verify`), never a pass, so the caller can log it; a missing or wrong answer is `false, nil`. A failed `Forget` after a right slider answer is `false` with the error | I/O takes a context and returns errors; PHP's throwing calls (`CounterStore`, GD) have no error value to return |
| CAPTCHA input | the parsed body: a field may be a string or an array (`name[]=`), and only a string counts | `url.Values`: a field counts only when sent exactly once, so a repeated field is refused as PHP refuses an array (`r.PostForm` keys `name[]` apart, and PHP keeps the last of repeated plain fields) | Go's form parser has no arrays; refusing ambiguity is the safe reading |
| CAPTCHA options | named constructor arguments with defaults (`new SliderCaptcha($secret, $counters, $clock, tolerance: 2)`) | an options struct per driver with `Default*Options()` (`ImageOptions`, `ProofOfWorkOptions`, `SliderOptions`, `ReCaptchaV3Options`), checked by the constructor with PHP's messages; a zero field is a value, not "the default" (a `MinDuration` or `MaxMisses` of 0 means something) | Go has no default arguments |
| `FormOptions` | constructor normalizes the locale; `?string $nonce` | a plain struct whose zero value is PHP's defaults; `Language()` normalizes the locale when read, `TextOr()` is `text()`; `Nonce` "" is PHP's null (PHP treats null and "" alike) | a value type needs no constructor |
| CAPTCHA constants | `ImageCaptcha::ANSWER`, `SliderCaptcha::MAX_BLIND_RATE`, ... | exported package constants with the driver's full name as prefix, as its type and options have it (`ImageAnswer`, `ProofOfWorkToken`, not `Pow...`, `SliderMaxBlindRate`, `ReCaptchaField`, `TurnstileVerifyURL`, ...); `SiteVerification` and `Html` stay unexported (`@internal` in PHP) | one package holds every driver |
| `Psr18FormPoster` | PSR-18 client and PSR-17 factories; `null` for a failed request, a non-2xx status or a body that is not a JSON array | `captcha.HTTPFormPoster` over `contracts.HTTPClient` with the context on the request; those failures are errors wrapping `ErrFormPost`. The body is `http_build_query()`'s RFC 1738 encoding byte for byte, but with the field names sorted (the stage 1 `contracts.FormPoster` takes a map); a JSON list is refused (only an object is an answer); at most 1 MiB of the answer is read. A nil client means an `*http.Client` with a `captcha.DefaultTimeout` (5 s) timeout that follows no redirects, as the alerts' and the edge drivers' defaults; with a client that follows them, a 301/302/303 turns the POST into a GET without the form, which the provider refuses | a Go map has no order; siteverify answers are small objects; a nil client is the Go default the other posters have |
| `FakeFormPoster` | a `null` reply stands for a provider that cannot be reached | `fakes.FormPoster` with a nil `Reply` returns `fakes.ErrUnreachable` | the poster reports failures as errors |
| CAPTCHA scripts and styles | read from `scripts/` and `styles/` with `file_get_contents()`, once per process; `RuntimeException` / `LogicException` when a file is missing or could end its element; `styles()` throws `LogicException` | copied verbatim into `captcha/assets/` and embedded (`go:embed`), still read once per process and checked the same way; a failure is an error wrapping `ErrScript` from `Form`. `Styles()` returns the embedded stylesheet and cannot fail; `TestHTMLShipsUsableScripts` checks the shipped files instead. The `HtmlTest` cases run on an in-memory file system instead of temporary files | no file to go missing at run time |
| HTML escaping | `htmlspecialchars(ENT_QUOTES \| ENT_SUBSTITUTE \| ENT_HTML5)`, `json_encode(JSON_HEX_*)`, `rawurlencode()` | the same, byte for byte (`escape` over `phpstr.Scrub`, `jsString`, `rawURLEncode`). A reCAPTCHA v3 site key that is not UTF-8 makes `Form` return an error where `json_encode` throws | |
| reCAPTCHA v3 score message | `sprintf('%s', $minScore)` | `strconv.FormatFloat(f, 'f', -1, 64)`: the same for every score a person types (`1.5`, `-0.5`, `2`); very large or tiny numbers are written out instead of PHP's `1.0E+25` | |
| Image CAPTCHA drawing | GD: `imagestring()` in font 5, `imagecopyresampled()`, `imageline()` with thickness 2, `imagepng()`; `RuntimeException` without GD | the standard library: GD's font 5 glyphs (9 x 15, `-Misc-Fixed-Bold-R-Normal-Sans-15`) for the alphabet's characters in `image_font.go`, an area-averaging resample like GD's, the same canvas sizes, colours, offsets and noise, `image/png`. The noise lines (`thickLine`) step along the longer axis and are two pixels wide across it, so a steep one (an image 80 wide and up to 200 high) stays continuous as GD's `imageline()` does; GD widens a sloped line by 1/cos of its angle, the port keeps two pixels. The picture is not byte-identical to GD's (it is random anyway); its size, look and difficulty are the same. No extension to check | no GD in Go, and no dependencies |
| Slider CAPTCHA drawing | GD truecolour images with 7-bit alpha, `imagefilledellipse` / `imagefilledrectangle` / `imagefilledpolygon` blended, `imagetruecolortopalette(false, 256)`, `imagejpeg(70)` for photos only where GD has JPEG, `imagescale()` | the same shapes, colours, alpha arithmetic (GD's `gdAlphaBlend` and PNG alpha conversion) and random draws on `image.RGBA` / `image.NRGBA`; the 256-colour palette by an own median cut over a 5-bit-per-channel histogram (no dither), each colour the mean of its pixels, so a flat picture keeps its colour; a photo is always a JPEG (quality 70), as the standard library always has JPEG, so PHP's "sends a photo as PNG when GD has no JPEG" case becomes "a drawn picture is always a PNG" in `TestSliderSendsAPhotoOfTheSitesAsJPEG` | no GD in Go |
| Slider backgrounds | JPEG, PNG, GIF or WebP that GD supports; "must be a readable JPEG, PNG, GIF or WebP file that GD supports." | JPEG, PNG or GIF (the standard library has no WebP decoder); the message says "must be a readable JPEG, PNG or GIF file." A background that can no longer be read when a form is drawn is an error wrapping `ErrBackground` (`The slider CAPTCHA background "..." cannot be read.`) where GD throws | no dependencies |
| Slider cache directory | `?string $cacheDirectory`: null for none, `''` refused | `SliderOptions.CacheDirectory`: "" for none, so PHP's "an empty cache directory" case has no Go counterpart. The scaled copy's name, HMAC keys, stamp (`realpath\|mtime\|size\|width\|height`), 0600 mode, temporary name and clean-up match PHP; the owner check is `syscall.Stat_t.Uid` against `os.Geteuid()` on Unix (`owner_unix.go`) and always passes elsewhere (`owner_other.go`), and the tests stand in for another user's file through the unexported `SliderCaptcha.owned` field (set to the real check by the constructor) instead of needing root. The processes of the PHP cache tests are emulated by forgetting the in-process copies | one Go process serves every request |
| Slider shared state | `static` arrays in `shape()` and `background()`, per PHP process | package-level maps behind a `sync.Mutex` (`shapes`, `backgrounds`), shared by every `SliderCaptcha` of the process. `backgrounds` holds one picture per file and puzzle size, the latest version's (keyed `realpath\|width\|height`, the stamp kept beside it), where PHP's static array adds one per version; as in PHP, a held picture costs a stat, and the header is read only when it is missing or stale | concurrent requests in one process; a long-lived process must not keep every version of a background replaced while it runs |
| Slider trail check | `TRAIL_PATTERN` (a PCRE with `{0,299}`) | parsed by hand (`parseTrail`), accepting exactly the same strings (`TestSliderRefusesMalformedOrOversizedAnswersBeforeWritingTheStore` adds a case per part of a point) | simpler than a 300-fold bounded repetition in RE2, and it yields the points the drag check reads |
| Slider concurrency test | "counts answers posted at once as they arrive" runs ten `Fiber`s that suspend after each store call | ten goroutines on a store that holds each call until every running request has made its call of the same round (`lockstep`), under `-race` | Go has goroutines, not fibers |
| `Alert` values | `?AlertKind $kind`, `?string $ip`, `array<string, string> $details` (labels as keys) | `Alert{Kind, Subject, Intro, Details []Detail, IP}` with exported fields; `""` stands for null in `Kind` and `IP`; `Details` is an ordered slice of label/value pairs, and `Alert.Detail(label)` looks one up | Go maps have no order; the kind and the address have no meaningful empty value, so `""` is null |
| `AlertWriter::forBan()` | one method taking `IpBanned\|BanEscalated`; methods return the `Alert` and throw on failure | `alerts.Writer` with `ForBan(*events.IPBanned)` and `ForEscalation(*events.BanEscalated)`; every method returns `(Alert, error)`, and an error is reported as `"@writer"` as PHP reports a throw | Go has no union types; errors are values |
| Alert senders and poster | `AlertSender::send(Alert)`, `WebhookPoster::post(string, string, array)` throwing `AlertFailed`; static `payload()` returns a PHP array | `Sender.Send(ctx, Alert) error`, `WebhookPoster.Post(ctx, channel, url, payload any) error`; `SlackPayload`, `DiscordPayload`, `TelegramPayload` return structs (`SlackMessage`, `DiscordMessage`, `TelegramMessage`) whose JSON keys come in PHP's order; `TelegramBotSender` takes `""` for Telegram's API server and has a `ChatID()` accessor | context first and errors as values (PORTING conventions); structs give the same JSON, key for key |
| `AlertFailed` / `InvalidAlertSetting` | `RuntimeException` / `InvalidArgumentException` subclasses; `AlertFailed::invalidRequest()`, `::unreachable()`, `::status()`; `$key` null for a channel's name | `*alerts.FailedError` (`Channel`) wrapping `alerts.ErrFailed`, built with `alerts.InvalidRequest`, `alerts.Unreachable`, `alerts.RefusedWithStatus`; `*alerts.InvalidSettingError` (`Key`, `""` for a channel's name) wrapping `alerts.ErrInvalidSetting`; `Suppressed`'s count check wraps `alerts.ErrInvalidArgument`. Messages verbatim | the errors convention; `Status` alone would be a vague function name |
| `AlertChannels` | `array<string, AlertSender>` keyed by name; numeric names become integer keys and are refused; `send()` returns `array<string, ?Throwable>`; `fromSettings()` takes `array<string, ?string>` | `NewChannels(...Channel)` and `BuildChannels([]ChannelFactory, ReportFunc, *slog.Logger)` keep the order of a slice; a name PHP would turn into an integer (`"0"`, `"123"`, `"-7"`; not `"0123"` or `"1.5"`) is refused with PHP's message; a name given twice is refused (`An alert channel's name must be unique; "ops" is given twice.`), by `BuildChannels` as any other bad name (reported, the factory not called); `Send` returns `[]Delivery{Channel, Err}`; `FromSettings` takes `map[string]string` (a missing key is null) and a `*slog.Logger` | a slice can repeat a name, which PHP's array keys cannot, so it is refused rather than silently overwritten |
| Alert failure reports | `?Closure(Throwable, string): void $report`; a closure that throws is logged; without one, `error_log()`; `AlertLog::describe()` names a foreign exception by its short class name, an anonymous class as "an exception" | `ReportFunc func(err error, source string) error`; a returned error is logged as PHP logs a throw ("..., and the report closure failed too."); without one, `Error` on the injected logger (`slog.Default()` when nil) with PHP's sentence; `alerts.Describe` names a foreign error by its package-qualified type (`url.Error`, `alerts_test.UnexpectedValueError`), and an error of an unexported or unnamed type (`errors.New`, `fmt.Errorf`) as "an error". Only an error that is itself a `*FailedError` or `*InvalidSettingError` (not one wrapping it) is quoted | Go errors are values, not throws; the library logs through `log/slog` (architecture rule); Go has no anonymous classes, and most Go errors are of unexported types, whose message may quote a URL |
| `Psr18WebhookPoster` | PSR-18 client and PSR-17 factories; `NetworkExceptionInterface` -> "network error", `RequestExceptionInterface` -> "request refused by the HTTP client", other exceptions by short class name | `alerts.NewHTTPWebhookPoster(contracts.HTTPClient)`; a nil client means an `*http.Client` with a 5-second timeout (`alerts.DefaultTimeout`) that follows no redirects, as PHP's docs ask of the client. A `*url.Error` (what `*http.Client` returns) whose cause is a `net.Error`, a timeout, a cancelled context, a cut answer or a TLS certificate that does not verify (`*tls.CertificateVerificationError`, `x509.UnknownAuthorityError`, `HostnameError`, `CertificateInvalidError`; Guzzle's `ConnectException`) -> "network error", any other `*url.Error` -> "request refused by the HTTP client", a bare `net.Error` -> "network error", anything else by its type's name (or nothing for an unexported type). A response with a nil body reads as an empty answer; a successful answer is drained up to `MaxErrorBodyBytes` so the keep-alive connection is reused. The limits are `alerts.MaxErrorBodyBytes` and `alerts.FailedErrorMaxDetail`. No User-Agent is set | Go has no PSR-17 factories; the stdlib client is the default the task asks for; `net/http` errors have no PSR interfaces |
| `AlertComposer` | named constructor arguments; `DateTimeZone\|string $timezone`; `array\|Closure $messages`; `MESSAGES` constant | `NewComposer(ComposerConfig{Site, URL, TimeZone, Location, Messages, MessagesFunc, Plural})`; `TimeZone` is an IANA name loaded with `time.LoadLocation` (`""` means UTC, where PHP refuses `''`; Go's `"Local"` is refused; PHP's abbreviations and offsets such as `"CST"` or `"+08:00"` are refused), `Location` stands for a `DateTimeZone`; `MessagesFunc` is the closure; the composer copies `Messages`; `DefaultMessages()` returns a copy of the English messages | Go has no named arguments or union types; a Go map constant cannot exist, and a copy keeps the defaults from being changed |
| `AlertThrottle` | named arguments `window`, `lookback`, `scope`; public readonly properties; exceptions from the store propagate; `Suppressed` times keep the clock's zone | `NewThrottle(counters, clock, ThrottleConfig)` with `DefaultThrottleConfig()`, so a zero window is still refused as in PHP; `Window()`, `Lookback()`, `Scope()`; `Hit` and `Due` take a ctx and return the store's error; `Suppressed` is built by `NewSuppressed` with getters, and its times are UTC | the config-struct convention of the filters; the composer writes every time in its own zone anyway |
| `SendBanAlerts` | `throttled()` / `unthrottled()` with named arguments; `$kinds` as `AlertKind` cases or their string values, anything else refused (PHP's "a number" case); `__invoke(object)`; `listeners()` keyed by class; `flush()` | `alerts.Throttled(channels, throttle, BanAlertsConfig)` and `alerts.Unthrottled(channels, BanAlertsConfig)` return `(*SendBanAlerts, error)`; `Kinds []enums.AlertKind` (a typed string, so values convert and a number cannot be passed; nil means the default, an empty non-nil slice means none); a nil `Writer` is the English `Composer`; `Handle(ctx, event)`, `Listeners() []dispatch.Listener`, `Flush(ctx)` | Go has no named arguments; the dispatcher takes typed listeners |
| `DeferredAlerts` | `__invoke(object)` keeps an event; `send()`; per-request PHP object | one per process (its `Listeners()` are registered once); `Begin(ctx)` puts a bucket for one request on its context, `Hold(ctx, event)` keeps the event in ctx's bucket, `Send(ctx)` sends that bucket only, so a request never waits for, or cancels, another's alerts. An event held with a ctx without a bucket goes to a process-wide bucket that `Send` with such a ctx sends. The Go-only `Pending(ctx)` counts ctx's held events, so the middleware flushes the response only when there is something to send (PHP's docs call `fastcgi_finish_request()` before `send()`; a flush on every request would drop `Content-Length`). Safe for concurrent use | Go has no `__invoke`; the listeners are process-wide, so the per-request state rides on the context |
| Cancelled request context | the script keeps running after the client aborts; the alert is sent | `SendBanAlerts.Handle`, `Flush` and `DeferredAlerts.Send` use `context.WithoutCancel(ctx)` (values kept), so a client that hangs up does not silence its ban's alerts; the HTTP client's timeout bounds the wait | parity: net/http cancels `r.Context()` when the client goes away |
| Panics in the alerts | `SendBanAlerts`, `AlertChannels` and `AlertLog` catch `Throwable` (including `Error`/`TypeError`) around every sender, the writer, the throttle and the report closure | Go recovers no panics from a user's `Sender`, `Writer` or `ReportFunc`; instead the nil values PHP's types rule out are refused at construction: `NewChannels` refuses a nil `Sender`, `BuildChannels` reports a factory with a nil `New` or one returning `(nil, nil)` (`The alert channel "x" has no sender.`, empty `Key`), `NewThrottle` refuses a nil store (key `counters`) and takes a nil clock as `clock.System`, `Throttled` refuses a nil throttle (key `throttle`) | a panic is a programming error in Go; recovering it would hide the bug |
| Alert log destination | `error_log()` | `BanAlertsConfig.Logger`, and the `logger` argument of `BuildChannels` / `FromSettings` (`*slog.Logger`, nil means `slog.Default()`); the message is PHP's sentence, with `source` (and, without a `ReportFunc`, the safe `error` description) as attributes | an injected logger, per the architecture rule |
| `Secret` | `__debugInfo()` shows `[redacted]`; `serialize()` throws a `LogicException`; `var_export()` and `(array)` cannot be refused | `alerts.Secret` keeps the value behind a pointer: `fmt` (`%v`, `%+v`, `%#v`, `%s`, `%q`, `%x`) and `log/slog` show `[redacted]`, and printing a sender (whose `Secret` sits in an unexported field `fmt` cannot ask) shows an address; `encoding/json`, `encoding.TextMarshaler` and `encoding/gob` are refused with `alerts.ErrNotSerialized` (PHP's message); a sender has no exported fields, so `json.Marshal` gives `{}` and `gob` refuses it | Go's equivalents of PHP's dump and serialize hooks; reflection could still read it, as PHP's `(array)` cast can |
| `PlainPhpAlertsTest` | SQLite through PDO (`PdoCounterStore`, `PdoRuleRepository`); `new BanIp(...)('198.51.100.7')`; `VisitorFactory::fromServerParams` | `plain_go_alerts_test.go` runs on the in-memory stores, bans with `actions.NewBanIP(...).Ban` and builds visitors with `httpx.VisitorFactory.FromRequest` | the module's SQLite driver is test-only in `storage/sqlstore` |
| `SendBanAlertsTest` events | "sends an alert for the kinds it is told to" also sends an `IpUnbanned` | sends an `events.CountersReset` instead | `IpUnbanned` comes with the other events in stage 6; any non-ban event checks the same thing |
| Edge interfaces | `Contracts\EdgeBlocklist`, `Contracts\EdgeHttp`, `Psr18EdgeHttp` over PSR-18 and PSR-17; `normalize()` returns `?EdgeEntry`; `read()` / `apply()` / `send()` throw `EdgeSyncFailed` | `edge.Blocklist` (`Normalize(Entry) (Entry, bool)`, `Read(ctx)`, `Apply(ctx, ...)`), `edge.Sender` (`Send(ctx, provider, method, url, headers, body)`), `edge.HTTPSender` over `contracts.HTTPClient` (`NewHTTPSender(nil)` builds an `*http.Client` with a 10 s timeout that follows no redirect); errors are returned. A URL or header Go refuses is "the request could not be built"; a body is read until an empty read or EOF, at most `MaxBody` bytes | `Contracts` keeps only dependency-free interfaces; Go names drop the package's prefix. `EdgeHttp` would be `edge.HTTP`: as a one-method interface it is named for its method (`Sender`), and its implementation `HTTPSender` as `captcha.HTTPFormPoster` and `alerts.HTTPWebhookPoster` are |
| Edge driver settings | named constructor arguments with defaults; `null` for an optional set, group, session token or project | `CloudflareConfig`, `AWSWAFConfig`, `AzureWAFConfig`, `GoogleConfig`, each with a `Default*Config()` holding PHP's defaults; `""` stands for `null`; `AzureWAFConfig.ValuesPerRule` 0 means the type's default (`FromSettings` still refuses a given 0, as PHP); a nil `Pause` sleeps and a nil `Clock` is the system clock | no named arguments in Go |
| Edge waits | `pause: Closure(int $millis)`, `usleep()` by default | `PauseFunc func(ctx, millis) error`; the default sleeps on a timer and returns `ctx.Err()` when the context is done first, which stops the driver | a cancelled sync must not wait out its polls |
| `EdgeSync` providers | `array<string, EdgeBlocklist>` keyed by name; integer keys refused; `run()` returns `array<string, EdgeSyncResult>` | `NewSync(desired, []Provider)` with `Provider{Name, Blocklist}`: names that PHP would key as integers, empty names, a name given twice and a nil `Blocklist` are refused (`*InvalidSettingError`, empty key); `Run(ctx, dryRun)` returns `[]SyncResult` in order. `EdgeProviders::build()` is `Build([]ProviderFactory, ReportFunc, *slog.Logger)`, which reports those refusals like a factory's error | Go maps are unordered; a slice keeps PHP's order |
| `EdgeProviders::fromSettings()` | `array<string, mixed>`; strings trimmed; ints taken for Azure's numbers, `true` for `azure_ipv6` | `FromSettings(http, map[string]any, ReportFunc, *slog.Logger)` with the same rules: a value that is not a string (a number for the three Azure numbers, `true` for `azure_ipv6`) counts as empty. A number is an `int`, and also (Go only) an `int64`, a `float64` or a `json.Number`, as `encoding/json` decodes one; a `float64` or `json.Number` that is not a whole number is refused as "must be a whole number", as a negative one is | settings come from a decoded configuration; `encoding/json` decodes `20` as `float64(20)`, which PHP's `json_decode` gives as `int` |
| `EdgeSafety` entries | `iterable<mixed>`; a non-string entry is refused as "int given" | `NewSafety([]string, []string, TrustedBotFunc)`: entries are strings, so the "not a string" case has no Go counterpart; `TrustedBotFunc` takes ctx and returns an error, which `DesiredBlocklist.For` returns | Go's types rule the case out |
| Edge JSON | `json_decode(..., true)`; `json_encode(JSON_UNESCAPED_SLASHES)` writes arrays in insertion order | decoded with `UseNumber` (a body that is not valid UTF-8 is not JSON, as `json_decode` fails on it); written by an ordered writer (`object`) with PHP's escapes (`\u00e9`, surrogate pairs, `\/` left as `/`). A decoded object written back (Azure's policy) has its keys sorted, where PHP keeps their order; values read from an object (Cloudflare's `errors` sent as an object) come in key order too | Go maps are unordered; Azure reads the policy by key |
| Edge failures | `EdgeSyncFailed` (`RuntimeException`, `$provider`) with static factories; `InvalidEdgeSetting` (`$key`, null for a provider's name); `EdgeLog::describe()` names a foreign exception by its short class name | `*edge.SyncFailedError` (`Provider`) wrapping `edge.ErrSyncFailed`, built by `InvalidRequest`, `Unreachable`, `Refused`, `SignInRefused`, `TooMany`, `Unexpected`, `OperationFailed`, `StillPending`; `*edge.InvalidSettingError` (`Key`, `""` for none) wrapping `ErrInvalidSetting`. `Describe` quotes the module's own errors and `context.Canceled` / `DeadlineExceeded` (Go only), and names any other error by its package-qualified type (`url.Error`), or "an error" for an unexported one | errors are values; a cancelled sync says so: `HTTPSender.Send` words a request the context ended as `Cloudflare could not be reached (context canceled).` (or `deadline exceeded`) rather than `(network error)`, and a pause or the rule store returns the context's error itself, which `Describe` quotes |
| Edge credentials | `AzureClientCredentials::accessToken(EdgeHttp, Clock, string $provider)`; `GoogleServiceAccount` reads any private key OpenSSL reads; `AccessToken` is a class | `AccessToken(ctx, http, clock)` always names the provider it belongs to ("Azure WAF", "Google Cloud Armor"); a Google key must be RSA, PEM-encoded PKCS #8 or PKCS #1 (what Google hands out), signed with `crypto/rsa` (RS256); the token is the unexported `accessToken`, kept in a `vault.Secret`; both credentials lock a mutex around the sign-in | each credential type serves one driver; stdlib crypto |
| Edge secrets | `Secret` for tokens and keys, `__debugInfo()` redacted, `serialize()` refused | `internal/vault.Secret` (shared with `alerts`): printing a driver or a credential with `fmt` shows no token, secret key, session token or private key (the RSA key and the token sit behind pointers). `ErrNotSerialized` keeps PHP's message verbatim ("A secret (a webhook URL, bot token or API token) ..."), which PHP's edge drivers throw too. Go only: `CloudflareConfig` and `AWSWAFConfig`, which hold the credentials in clear until the driver is built, print and log them redacted (`String`, `GoString`, `LogValue`); encoding them is documented as unsafe | stage 7 moved the type out of `alerts`; a config is a plain struct, often printed while debugging |
| Edge dependencies | the types rule out a null `EdgeHttp`, `GoogleServiceAccount`, `AzureClientCredentials` or `DesiredBlocklist` | refused at construction, as the alerts do: `NewSync` with a nil `*DesiredBlocklist` (empty key), `NewGoogleAddressGroups` with a nil account (key `google_credentials`), `NewAzureWAFPolicy` with nil credentials (empty key); a nil `Sender` in any driver means `NewHTTPSender(nil)` | a nil would panic later inside `Run`, which never fails |
| Azure resource group | `/^[-\w.()]{0,89}[-\w()]\z/u` | `\w` as PCRE2 10.44's UCP `\w` (PHP 8.4): `[\p{L}\p{N}\p{Mn}\p{Pc}]` | RE2's `\w` is ASCII |
| `PlainPhpEdgeTest` | runs the edge example of `docs/3.x/without-laravel.md` with `eval()`, over SQLite through PDO and a PSR-18 client answering as Cloudflare | `plain_go_edge_test.go` writes the example in Go (`runEdgeExample`) over the in-memory rule store and `edge.NewHTTPSender(fakes.Cloudflare)`; settings from the environment through `t.Setenv` | Go has no `eval`; the SQLite driver is test-only (as `plain_go_alerts_test.go`) |
| Action signatures | invokable classes; an optional `?int $seconds` (`BanIp`, `AllowIp`); `UnbanIp`/`RevokeAllow` return `?Rule`; `PruneExpired(?int $logDays)` | a method per action, with the context first and an error last: `BanIP.Ban(ctx, ip)` and `BanFor(ctx, ip, seconds)`, `AllowIP.Allow`/`AllowFor`; `UnbanIP.Unban` and `RevokeAllow.Revoke` return `(rules.Rule, bool, error)` (false for no rule); `PruneExpired.Prune(ctx, *int)` | Go has no optional arguments or nullable values; I/O takes a context and returns errors |
| `UpdateSettings` key order | keys are checked, sealed and stored in the order of the `$values` array; `SettingsUpdated::$stored` and the `$check` list follow it | the keys are sorted first, so `events.SettingsUpdated.Stored` and the changed list passed to `Check` are in sorted order (`ArrangePipeline`'s event lists `pipeline.disabled`, `pipeline.enabled`, `pipeline.order`) | Go maps have no insertion order; sorting makes the order stable |
| `SecretBox` | `seal(string): string`, `open(string): string`, throwing `UnreadableSecret` | `Seal(ctx, secret) (string, error)` and `Open(ctx, sealed) (string, error)`; the Go-only `settings.AESGCMBox` (AES-256-GCM, a 32-byte key, a `crypto/rand` nonce, `aesgcm1:` + base64url) is a ready box, where PHP leaves the box to Laravel's encrypter; a value sealed by one side cannot be opened by the other unless both use the same box, so a PHP and a Go service sharing a settings table share the plain settings, not the credentials | a box may call a KMS; a plain-Go site needs one without Laravel |
| Settings values | `Settings::get(string $key, mixed $default)`; PHP arrays for lists and sections | `Get(key) (any, bool)`; typed getters `Bool`, `Int`, `NullableInt`, `Strings` returning errors; static configuration as nested `map[string]any`, never mutated (copied on write) | Go has no `mixed` default; a wrong type is an error, not a cast |
| Setting normalization | PHP's `int` and `bool` filters on PHP values | every Go integer kind is an int (floats refused, strings must be `-?[0-9]{1,18}`); a bool follows `FILTER_VALIDATE_BOOL` (trimmed, ASCII case); a list is a `[]any` or any slice, never a map (a JSON object is not a list) | Go values come typed, from code or `encoding/json` |
| `SyncEdge` | `$unbuilt` keyed by provider name; results keyed by name, the first kept; a store failure throws | `UnbuiltProvider` values in a slice, reported first, a later result with the same name dropped; `Sync` returns the results together with the store's or a listener's error | Go has no ordered maps; the results of the providers that ran are not lost to a store error |
| `ResolveChallenge` | `CaptchaInterface::verify()` returns a bool | `captcha.Captcha.Verify` returns `(bool, error)`; an error counts as `Failed` and is logged at debug level through the `*slog.Logger` given to `NewResolveChallenge` (nil: none) | a CAPTCHA provider that cannot be reached fails the answer, as in PHP, without the error being lost |
| `EdgeSynced` | `array<string, EdgeSyncResult>` keyed by provider | `Results []edge.SyncResult` in run order, with `Succeeded()` | Go has no ordered maps |
| `FakeCaptcha` | `tests/Core/Fakes/FakeCaptcha.php` | `internal/fakes/fakecaptcha` (its own package) | `captcha`'s tests import `internal/fakes`; one package for both would be a cycle |
| Middleware | none in Core: the plain PHP front controller of `docs/3.x/without-laravel.md` (Laravel has its own middleware) | package `middleware` (Go only): the same flow as `func(http.Handler) http.Handler`; a request that cannot be inspected answers 503 (PHP lets the error stop the request) or, with `FailOpen`, reaches the handler; a solved challenge redirects to the request's own path and query, and to `/` when that would leave the site (`//host`); `Retry-After` is read from any integer type in the verdict's context and capped at `math.MaxInt32` seconds so it fits an `int` on 32-bit platforms; `Options.Challenges` is the `middleware.ChallengeResolver` interface, which `*actions.ResolveChallenge` satisfies | net/http is Go's common ground for every router |
| `PlainPhpSetupTest` | the front controller over SQLite through PDO, with `$_SERVER`/`$_POST` | `plain_go_setup_test.go` runs the same three cases on the in-memory stores, building visitors from `*http.Request`s with `httpx.VisitorFactory.FromRequest`, with `fakecaptcha.Captcha`; the middleware's end-to-end tests run the flow again over `httptest.Server` | the module's SQLite driver is test-only in `storage/sqlstore` |
| `ReleaseTest` "suggests packages" | `composer.json` `suggest` names packages for classes that exist | `release_test.go` checks that every package of this module imported in `README.md` and `docs/*.md` exists (and is not internal); `docs_examples_test.go` and `middleware/example_test.go` compile the docs' examples | a Go module has no `suggest` |
