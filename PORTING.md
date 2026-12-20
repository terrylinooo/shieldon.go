# Porting Shieldon 3.x Core to Go

This repository ports **Shieldon 3.x Core** (`src/Core` of
<https://github.com/terrylinooo/shieldon>, branch `3.x`) to Go. The PHP code is
the source of truth for behaviour; `src/Laravel` is out of scope.

The aim is behaviour parity (same detection semantics, defaults, thresholds,
ordering, error conditions, data formats and stored schema) with idiomatic Go
design, not a line-by-line transliteration. Every intentional difference from
PHP is listed under [Deviations from PHP](#deviations-from-php).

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
| actions / queries / alerts depend only on Core and PSR | covered by the stdlib-or-module rule; in addition a dependency-direction map keeps the leaves leaves: `enums`, `contracts`, `clock` and `auth` import no module package, `ipnet`, `access` and `branding` only `enums`, `dispatch` only `contracts`, `dns` only `contracts` and `ipnet`. Entries are added as stages land |
| enums live only in the enums folder | outside `enums`, no package declares a type over a string or integer together with constants of that type (typed constants, `iota` runs and conversions such as `Level(1)` all count; tests are exempt) |
| (Go only) | no package name shadows a stdlib package (`ipnet`, not `net`; `httpx`, not `http`) |
| (Go only) | `panic` only with an `// unreachable:` justification on the line above |
| (Go only) | `scripts/coverage.go` itself fails on an empty profile, an uncovered block, a marker without a reason and a marker inside a string (`TestArchCoverageGate`) |

PHP rules that translate to Go but have nothing to check yet are enforced in
the stage that adds the code they govern:

| PHP rule | Go enforcement | Stage |
| --- | --- | --- |
| rules are stages, filters are stages | a compile-time assertion `var _ inspection.Stage = (*X)(nil)` per check and filter, next to its type | 3 |
| the shared rule SQL stays inside the storage layer (`RuleSql`) | `ruleSQL` is unexported in `storage/sqlstore` | 4 |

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
- Identifiers follow Go initialisms: `IpAddress` -> `IPAddress`,
  `RdnsRule` -> `RDNSRule`, `EdgeHttp` -> `EdgeHTTP`, `Url` -> `URL`,
  `Id` -> `ID`.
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
`AlertWriter`, `WebhookPoster` -> `alerts`, `EdgeBlocklist`, `EdgeHTTP`,
`EdgeStateRepository` -> `edge`. Only dependency-free interfaces stay in
`contracts`. Known PHP cycles to break the same way:

- `Http\EdgeRanges` uses `Edge\EdgeSafety::RESERVED` -> the reserved list
  moves to `ipnet.ReservedRanges`; `edge.EdgeSafety` uses it from there.
- `Inspection\BanRequest`, `Inspection\Rules\HoneypotRule` (Go
  `inspection/checks`) and `Settings\SettingsSchema` use
  `Actions\BanIp::MAX_SECONDS` (and `AllowIp::MAX_SECONDS` aliases it) ->
  `rules.MaxBanSeconds`.
- `Events\EdgeSynced` (needs `Edge\EdgeSyncResult`) while `Edge` emits
  alerts that read events -> the sync result type moves to a leaf package
  or the event moves into `edge`; decided in stage 7.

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
| `Http/EdgeRanges/*.php` (generated range data) | `httpx/edge_ranges_*.go`, same data and order |

### Sync and async

PHP runs synchronously, one request per process. The Go API is synchronous
too: every call returns when its work is done, and the library starts no
goroutines of its own. Work PHP defers to the end of a request
(`DeferredAlerts`) is flushed explicitly (`Flush(ctx)`), which the middleware
does after the wrapped handler returns. Shared state (in-memory stores, the
CAPTCHA and DNS caches) is safe for concurrent use (`sync.Mutex`), because one
Go process serves many requests at once; tests run with `-race`.

### Middleware

Stage 8 adds package `middleware`: `func(http.Handler) http.Handler`, usable
from Gin (`gin.WrapH`), Echo (`echo.WrapMiddleware`) and Chi (`r.Use`)
through their std adapters, with no dependency on any of them.

## Stage plan

Stages follow the dependency order of `src/Core`; each stage ports its
PHP files and every test under its test paths, and ends with
`scripts/check.sh` green.

| Stage | Scope (PHP) | Go packages |
| --- | --- | --- |
| 0 | Gates: `check.sh`, CI, architecture test, coverage gate, metadata, this file | root (placeholder `UserAgent`) |
| 1 | `Enums`, the `Contracts` that name no later module (`Clock`, `CounterStore`, `HostnameResolver`, `FormPoster`, `SettingsRepository`, plus the PSR-14/16/18 interfaces), `Clock`, `Net`, `Dns`, `Dispatch`, `Access`, `Auth`, `Branding`, and the `Events` that name no later module (`CountersReset`, `ExpiredPruned`, `SettingsUpdated`) | `enums`, `contracts`, `clock`, `ipnet`, `dns`, `dispatch`, `access`, `auth`, `branding`, `events`, `internal/fakes`, `internal/phpstr` |
| 2 | `Http` (incl. `EdgeRanges` data, `VisitorFactory`), `Inspection` value types (`Visitor`, `Verdict`, `Stage`, `StageDescription`, `DescribedStage`, `Resettable`), `Rules`, `Probes`, `Honeypot`, `Components` | `httpx`, `inspection`, `rules`, `probes`, `honeypot`, `components` |
| 3 | `Inspection/Rules`, `Inspection/Filters`, `InspectionPipeline`, `Tripwire`, `BanRequest`, `Pipeline` | `inspection/checks`, `inspection/filters`, `inspection`, `pipeline` |
| 4 | `Storage` (in-memory, PDO, SimpleCache) with the shared store suites of `tests/Contracts`, `Settings`, `Logs`, `Queries` | `storage`, `storage/sqlstore`, `storage/cachestore`, `settings`, `logs`, `queries` |
| 5 | the other `Events` (they carry rules, visitors, verdicts), `Actions`, `Firewall` | `events`, `actions`, `shieldon` |
| 6 | `Captcha` (image, slider, proof of work, reCAPTCHA v2/v3, Turnstile, HTML, assets) | `captcha` |
| 7 | `Alerts` (Slack, Discord, Telegram, throttle, deferred), `Edge` (Cloudflare, AWS WAF, Azure WAF, Google Cloud Armor, sync) | `alerts`, `edge` |
| 8 | net/http middleware, plain-PHP end-to-end tests (`PlainPhp*Test`), `ReleaseTest`, `CoverageEdgesTest` | `middleware`, root tests |

## Checklist

Status per PHP file: `todo` or `done`. Target paths are the planned Go
files; they may be refined when the stage is ported (the change is then
recorded here).

| PHP file | Go target | Stage | Status |
| --- | --- | --- | --- |
| `src/Core/Access/Permissions.php` | `access/permissions.go` | 1 | done |
| `src/Core/Actions/AllowIp.php` | `actions/allow_ip.go` | 5 | todo |
| `src/Core/Actions/ArrangePipeline.php` | `actions/arrange_pipeline.go` | 5 | todo |
| `src/Core/Actions/BanIp.php` | `actions/ban_ip.go` | 5 | todo |
| `src/Core/Actions/KeepOffEdge.php` | `actions/keep_off_edge.go` | 5 | todo |
| `src/Core/Actions/PruneExpired.php` | `actions/prune_expired.go` | 5 | todo |
| `src/Core/Actions/ResetCounters.php` | `actions/reset_counters.go` | 5 | todo |
| `src/Core/Actions/ResolveChallenge.php` | `actions/resolve_challenge.go` | 5 | todo |
| `src/Core/Actions/RevokeAllow.php` | `actions/revoke_allow.go` | 5 | todo |
| `src/Core/Actions/SyncEdge.php` | `actions/sync_edge.go` | 5 | todo |
| `src/Core/Actions/UnbanIp.php` | `actions/unban_ip.go` | 5 | todo |
| `src/Core/Actions/UpdateSettings.php` | `actions/update_settings.go` | 5 | todo |
| `src/Core/Alerts/Alert.php` | `alerts/alert.go` | 7 | todo |
| `src/Core/Alerts/AlertChannels.php` | `alerts/alert_channels.go` | 7 | todo |
| `src/Core/Alerts/AlertComposer.php` | `alerts/alert_composer.go` | 7 | todo |
| `src/Core/Alerts/AlertFailed.php` | `alerts/alert_failed.go` | 7 | todo |
| `src/Core/Alerts/AlertLog.php` | `alerts/alert_log.go` | 7 | todo |
| `src/Core/Alerts/AlertThrottle.php` | `alerts/alert_throttle.go` | 7 | todo |
| `src/Core/Alerts/DeferredAlerts.php` | `alerts/deferred_alerts.go` | 7 | todo |
| `src/Core/Alerts/DiscordWebhookSender.php` | `alerts/discord_webhook_sender.go` | 7 | todo |
| `src/Core/Alerts/InvalidAlertSetting.php` | `alerts/invalid_alert_setting.go` | 7 | todo |
| `src/Core/Alerts/Psr18WebhookPoster.php` | `alerts/http_webhook_poster.go` | 7 | todo |
| `src/Core/Alerts/Secret.php` | `alerts/secret.go` | 7 | todo |
| `src/Core/Alerts/SendBanAlerts.php` | `alerts/send_ban_alerts.go` | 7 | todo |
| `src/Core/Alerts/SlackWebhookSender.php` | `alerts/slack_webhook_sender.go` | 7 | todo |
| `src/Core/Alerts/Suppressed.php` | `alerts/suppressed.go` | 7 | todo |
| `src/Core/Alerts/TelegramBotSender.php` | `alerts/telegram_bot_sender.go` | 7 | todo |
| `src/Core/Alerts/ThrottleDecision.php` | `alerts/throttle_decision.go` | 7 | todo |
| `src/Core/Alerts/Truncate.php` | `alerts/truncate.go` | 7 | todo |
| `src/Core/Alerts/WebhookUrl.php` | `alerts/webhook_url.go` | 7 | todo |
| `src/Core/Auth/Base32.php` | `auth/base32.go` | 1 | done |
| `src/Core/Auth/RecoveryCodes.php` | `auth/recovery_codes.go` | 1 | done |
| `src/Core/Auth/Totp.php` | `auth/totp.go` | 1 | done |
| `src/Core/Branding/InvalidLogo.php` | `branding/invalid_logo.go` (`InvalidLogoError`) | 1 | done |
| `src/Core/Branding/Logo.php` | `branding/logo.go` | 1 | done |
| `src/Core/Captcha/CaptchaInterface.php` | `captcha/captcha_interface.go` | 6 | todo |
| `src/Core/Captcha/FormOptions.php` | `captcha/form_options.go` | 6 | todo |
| `src/Core/Captcha/HasStyles.php` | `captcha/has_styles.go` | 6 | todo |
| `src/Core/Captcha/Html.php` | `captcha/html.go` | 6 | todo |
| `src/Core/Captcha/ImageCaptcha.php` | `captcha/image_captcha.go` | 6 | todo |
| `src/Core/Captcha/ProofOfWorkCaptcha.php` | `captcha/proof_of_work_captcha.go` | 6 | todo |
| `src/Core/Captcha/Psr18FormPoster.php` | `captcha/http_form_poster.go` | 6 | todo |
| `src/Core/Captcha/ReCaptcha.php` | `captcha/recaptcha.go` | 6 | todo |
| `src/Core/Captcha/ReCaptchaV3.php` | `captcha/recaptcha_v3.go` | 6 | todo |
| `src/Core/Captcha/SiteVerification.php` | `captcha/site_verification.go` | 6 | todo |
| `src/Core/Captcha/SliderCaptcha.php` | `captcha/slider_captcha.go` | 6 | todo |
| `src/Core/Captcha/Turnstile.php` | `captcha/turnstile.go` | 6 | todo |
| `src/Core/Captcha/scripts/challenge-form.js` | `captcha/assets/scripts/challenge-form.js` (go:embed, copied verbatim) | 6 | todo |
| `src/Core/Captcha/scripts/inline.js` | `captcha/assets/scripts/inline.js` (go:embed, copied verbatim) | 6 | todo |
| `src/Core/Captcha/scripts/proof-of-work.js` | `captcha/assets/scripts/proof-of-work.js` (go:embed, copied verbatim) | 6 | todo |
| `src/Core/Captcha/scripts/slider.js` | `captcha/assets/scripts/slider.js` (go:embed, copied verbatim) | 6 | todo |
| `src/Core/Captcha/styles/slider.css` | `captcha/assets/styles/slider.css` (go:embed, copied verbatim) | 6 | todo |
| `src/Core/Clock/FrozenClock.php` | `clock/frozen_clock.go` | 1 | done |
| `src/Core/Clock/SystemClock.php` | `clock/system_clock.go` | 1 | done |
| `src/Core/Clock/Timestamp.php` | `clock/timestamp.go` (`clock.At`, `Truncate`, `Nullable`) | 1 | done |
| `src/Core/Components/Component.php` | `components/component.go` | 2 | todo |
| `src/Core/Components/ComponentStage.php` | `components/component_stage.go` | 2 | todo |
| `src/Core/Components/Condition.php` | `components/condition.go` | 2 | todo |
| `src/Core/Components/Glob.php` | `components/glob.go` | 2 | todo |
| `src/Core/Components/InvalidComponent.php` | `components/invalid_component.go` | 2 | todo |
| `src/Core/Contracts/AlertSender.php` | `alerts/sender.go` (interface AlertSender) | 7 | todo |
| `src/Core/Contracts/AlertWriter.php` | `alerts/writer.go` (interface AlertWriter) | 7 | todo |
| `src/Core/Contracts/AppRoutes.php` | `probes/app_routes.go` (interface AppRoutes) | 2 | todo |
| `src/Core/Contracts/Clock.php` | `contracts/clock.go` | 1 | done |
| `src/Core/Contracts/ComponentRepository.php` | `components/repository.go` (interface ComponentRepository) | 2 | todo |
| `src/Core/Contracts/CounterStore.php` | `contracts/counter_store.go` | 1 | done |
| `src/Core/Contracts/EdgeBlocklist.php` | `edge/blocklist.go` (interface EdgeBlocklist) | 7 | todo |
| `src/Core/Contracts/EdgeHttp.php` | `edge/edge_http.go` (interface EdgeHTTP) | 7 | todo |
| `src/Core/Contracts/EdgeStateRepository.php` | `edge/state_repository.go` (interface EdgeStateRepository) | 7 | todo |
| `src/Core/Contracts/FormPoster.php` | `contracts/form_poster.go` | 1 | done |
| `src/Core/Contracts/HostnameResolver.php` | `contracts/hostname_resolver.go` | 1 | done |
| `src/Core/Contracts/LogRepository.php` | `logs/repository.go` (interface LogRepository) | 4 | todo |
| `src/Core/Contracts/RuleRepository.php` | `rules/repository.go` (interface RuleRepository) | 2 | todo |
| `src/Core/Contracts/SecretBox.php` | `settings/secret_box.go` (interface SecretBox) | 4 | todo |
| `src/Core/Contracts/SettingsRepository.php` | `contracts/settings_repository.go` | 1 | done |
| `src/Core/Contracts/WebhookPoster.php` | `alerts/webhook_poster.go` (interface WebhookPoster) | 7 | todo |
| `src/Core/Dispatch/EventDispatcher.php` | `dispatch/event_dispatcher.go` | 1 | done |
| `src/Core/Dns/CachedResolver.php` | `dns/cached_resolver.go` | 1 | done |
| `src/Core/Dns/ForwardConfirmation.php` | `dns/forward_confirmation.go` (`dns.PointsBack`) | 1 | done |
| `src/Core/Dns/SystemResolver.php` | `dns/system_resolver.go` | 1 | done |
| `src/Core/Edge/AccessToken.php` | `edge/access_token.go` | 7 | todo |
| `src/Core/Edge/AwsSigV4.php` | `edge/aws_sig_v4.go` | 7 | todo |
| `src/Core/Edge/AwsWafIpSets.php` | `edge/aws_waf_ip_sets.go` | 7 | todo |
| `src/Core/Edge/AzureClientCredentials.php` | `edge/azure_client_credentials.go` | 7 | todo |
| `src/Core/Edge/AzureWafPolicy.php` | `edge/azure_waf_policy.go` | 7 | todo |
| `src/Core/Edge/CloudflareIpList.php` | `edge/cloudflare_ip_list.go` | 7 | todo |
| `src/Core/Edge/DesiredBlocklist.php` | `edge/desired_blocklist.go` | 7 | todo |
| `src/Core/Edge/DesiredSet.php` | `edge/desired_set.go` | 7 | todo |
| `src/Core/Edge/EdgeEntry.php` | `edge/edge_entry.go` | 7 | todo |
| `src/Core/Edge/EdgeJson.php` | `edge/edge_json.go` | 7 | todo |
| `src/Core/Edge/EdgeLog.php` | `edge/edge_log.go` | 7 | todo |
| `src/Core/Edge/EdgeProviders.php` | `edge/edge_providers.go` | 7 | todo |
| `src/Core/Edge/EdgeResponse.php` | `edge/edge_response.go` | 7 | todo |
| `src/Core/Edge/EdgeSafety.php` | `edge/edge_safety.go` | 7 | todo |
| `src/Core/Edge/EdgeSet.php` | `edge/edge_set.go` | 7 | todo |
| `src/Core/Edge/EdgeSync.php` | `edge/edge_sync.go` | 7 | todo |
| `src/Core/Edge/EdgeSyncFailed.php` | `edge/edge_sync_failed.go` | 7 | todo |
| `src/Core/Edge/EdgeSyncRecord.php` | `edge/edge_sync_record.go` | 7 | todo |
| `src/Core/Edge/EdgeSyncResult.php` | `edge/edge_sync_result.go` | 7 | todo |
| `src/Core/Edge/GoogleAddressGroups.php` | `edge/google_address_groups.go` | 7 | todo |
| `src/Core/Edge/GoogleServiceAccount.php` | `edge/google_service_account.go` | 7 | todo |
| `src/Core/Edge/InvalidEdgeSetting.php` | `edge/invalid_edge_setting.go` | 7 | todo |
| `src/Core/Edge/Psr18EdgeHttp.php` | `edge/http_edge_client.go` | 7 | todo |
| `src/Core/Enums/AccessAction.php` | `enums/access_action.go` | 1 | done |
| `src/Core/Enums/AccessResource.php` | `enums/access_resource.go` | 1 | done |
| `src/Core/Enums/Action.php` | `enums/action.go` | 1 | done |
| `src/Core/Enums/AlertKind.php` | `enums/alert_kind.go`; `fromEvent()` -> package `alerts` (stage 7), since it names the events | 1 | done |
| `src/Core/Enums/AwsWafScope.php` | `enums/aws_waf_scope.go` | 1 | done |
| `src/Core/Enums/AzureMatchVariable.php` | `enums/azure_match_variable.go` | 1 | done |
| `src/Core/Enums/AzureWafPolicyType.php` | `enums/azure_waf_policy_type.go` | 1 | done |
| `src/Core/Enums/ChallengeOutcome.php` | `enums/challenge_outcome.go` | 1 | done |
| `src/Core/Enums/ComponentAction.php` | `enums/component_action.go` | 1 | done |
| `src/Core/Enums/ComponentMatch.php` | `enums/component_match.go` | 1 | done |
| `src/Core/Enums/ConditionField.php` | `enums/condition_field.go` | 1 | done |
| `src/Core/Enums/ConditionOperator.php` | `enums/condition_operator.go` | 1 | done |
| `src/Core/Enums/Dialect.php` | `enums/dialect.go`; `of(PDO)` -> `storage/sqlstore` (stage 4), since it reads a database handle | 1 | done |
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
| `src/Core/Events/AllowRevoked.php` | `events/allow_revoked.go` | 5 | todo |
| `src/Core/Events/BanEscalated.php` | `events/ban_escalated.go` | 5 | todo |
| `src/Core/Events/CaptchaPassed.php` | `events/captcha_passed.go` | 5 | todo |
| `src/Core/Events/CountersReset.php` | `events/counters_reset.go` | 1 | done |
| `src/Core/Events/EdgeSynced.php` | `events/edge_synced.go` | 5 | todo |
| `src/Core/Events/ExpiredPruned.php` | `events/expired_pruned.go` | 1 | done |
| `src/Core/Events/IpAllowed.php` | `events/ip_allowed.go` | 5 | todo |
| `src/Core/Events/IpBanned.php` | `events/ip_banned.go` | 5 | todo |
| `src/Core/Events/IpUnbanned.php` | `events/ip_unbanned.go` | 5 | todo |
| `src/Core/Events/SettingsUpdated.php` | `events/settings_updated.go` | 1 | done |
| `src/Core/Events/VisitorBlocked.php` | `events/visitor_blocked.go` | 5 | todo |
| `src/Core/Firewall.php` | `firewall.go` | 5 | todo |
| `src/Core/Honeypot/InvalidTrapFile.php` | `honeypot/invalid_trap_file.go` | 2 | todo |
| `src/Core/Honeypot/Trap.php` | `honeypot/trap.go` | 2 | todo |
| `src/Core/Honeypot/TrapFile.php` | `honeypot/trap_file.go` | 2 | todo |
| `src/Core/Honeypot/TrapGenerator.php` | `honeypot/trap_generator.go` | 2 | todo |
| `src/Core/Honeypot/TrapSet.php` | `honeypot/trap_set.go` | 2 | todo |
| `src/Core/Http/EdgeRanges.php` | `httpx/edge_ranges.go` | 2 | todo |
| `src/Core/Http/EdgeRanges/aws.php` | `httpx/edge_ranges_aws.go` (generated data) | 2 | todo |
| `src/Core/Http/EdgeRanges/azure.php` | `httpx/edge_ranges_azure.go` (generated data) | 2 | todo |
| `src/Core/Http/EdgeRanges/cloudflare.php` | `httpx/edge_ranges_cloudflare.go` (generated data) | 2 | todo |
| `src/Core/Http/EdgeRanges/google.php` | `httpx/edge_ranges_google.go` (generated data) | 2 | todo |
| `src/Core/Http/ProxyRanges.php` | `httpx/proxy_ranges.go` | 2 | todo |
| `src/Core/Http/RequestPath.php` | `httpx/request_path.go` | 2 | todo |
| `src/Core/Http/VisitorFactory.php` | `httpx/visitor_factory.go` | 2 | todo |
| `src/Core/Inspection/BanRequest.php` | `inspection/ban_request.go` | 3 | todo |
| `src/Core/Inspection/DescribedStage.php` | `inspection/described_stage.go` | 2 | todo |
| `src/Core/Inspection/Filters/CookieFilter.php` | `inspection/filters/cookie_filter.go` | 3 | todo |
| `src/Core/Inspection/Filters/FrequencyFilter.php` | `inspection/filters/frequency_filter.go` | 3 | todo |
| `src/Core/Inspection/Filters/MultiSessionFilter.php` | `inspection/filters/multi_session_filter.go` | 3 | todo |
| `src/Core/Inspection/Filters/RefererFilter.php` | `inspection/filters/referer_filter.go` | 3 | todo |
| `src/Core/Inspection/Filters/SessionLimitFilter.php` | `inspection/filters/session_limit_filter.go` | 3 | todo |
| `src/Core/Inspection/Filters/Window.php` | `inspection/filters/window.go` | 3 | todo |
| `src/Core/Inspection/InspectionPipeline.php` | `inspection/inspection_pipeline.go` | 3 | todo |
| `src/Core/Inspection/Resettable.php` | `inspection/resettable.go` | 2 | todo |
| `src/Core/Inspection/Rules/Fragments.php` | `inspection/checks/fragments.go` | 3 | todo |
| `src/Core/Inspection/Rules/HeaderRule.php` | `inspection/checks/header_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/HoneypotRule.php` | `inspection/checks/honeypot_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/IpRule.php` | `inspection/checks/ip_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/ProbeRule.php` | `inspection/checks/probe_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/RdnsRule.php` | `inspection/checks/rdns_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/RuleListRule.php` | `inspection/checks/rule_list_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/TrustedBot.php` | `inspection/checks/trusted_bot.go` | 3 | todo |
| `src/Core/Inspection/Rules/TrustedBotRule.php` | `inspection/checks/trusted_bot_rule.go` | 3 | todo |
| `src/Core/Inspection/Rules/UserAgentRule.php` | `inspection/checks/user_agent_rule.go` | 3 | todo |
| `src/Core/Inspection/Stage.php` | `inspection/stage.go` | 2 | todo |
| `src/Core/Inspection/StageDescription.php` | `inspection/stage_description.go` | 2 | todo |
| `src/Core/Inspection/Tripwire.php` | `inspection/tripwire.go` | 3 | todo |
| `src/Core/Inspection/Verdict.php` | `inspection/verdict.go` | 2 | todo |
| `src/Core/Inspection/Visitor.php` | `inspection/visitor.go` | 2 | todo |
| `src/Core/Logs/LogEntry.php` | `logs/log_entry.go` | 4 | todo |
| `src/Core/Logs/LogQuery.php` | `logs/log_query.go` | 4 | todo |
| `src/Core/Net/Hostname.php` | `ipnet/hostname.go` (`NormalizeHostname`, `HostnameWithin`) | 1 | done |
| `src/Core/Net/IpAddress.php` | `ipnet/ip_address.go` | 1 | done |
| `src/Core/Net/IpRange.php` | `ipnet/ip_range.go` | 1 | done |
| `src/Core/Net/IpSet.php` | `ipnet/ip_set.go` | 1 | done |
| `src/Core/Pipeline/BuiltinStages.php` | `pipeline/builtin_stages.go` | 3 | todo |
| `src/Core/Pipeline/OrderFinding.php` | `pipeline/order_finding.go` | 3 | todo |
| `src/Core/Pipeline/OrderJudge.php` | `pipeline/order_judge.go` | 3 | todo |
| `src/Core/Pipeline/PipelineEntry.php` | `pipeline/pipeline_entry.go` | 3 | todo |
| `src/Core/Pipeline/PipelineLayout.php` | `pipeline/pipeline_layout.go` | 3 | todo |
| `src/Core/Pipeline/PipelineRefused.php` | `pipeline/pipeline_refused.go` | 3 | todo |
| `src/Core/Pipeline/PipelineTrial.php` | `pipeline/pipeline_trial.go` | 3 | todo |
| `src/Core/Pipeline/TrialStep.php` | `pipeline/trial_step.go` | 3 | todo |
| `src/Core/Probes/DefaultCatalogue.php` | `probes/default_catalogue.go` | 2 | todo |
| `src/Core/Probes/InvalidProbePattern.php` | `probes/invalid_probe_pattern.go` | 2 | todo |
| `src/Core/Probes/ProbeCatalogue.php` | `probes/probe_catalogue.go` | 2 | todo |
| `src/Core/Probes/ProbeMatch.php` | `probes/probe_match.go` | 2 | todo |
| `src/Core/Probes/ProbePattern.php` | `probes/probe_pattern.go` | 2 | todo |
| `src/Core/Probes/StaticAppRoutes.php` | `probes/static_app_routes.go` | 2 | todo |
| `src/Core/Queries/DailyCount.php` | `queries/daily_count.go` | 4 | todo |
| `src/Core/Queries/Dashboard.php` | `queries/dashboard.go` | 4 | todo |
| `src/Core/Queries/DashboardStats.php` | `queries/dashboard_stats.go` | 4 | todo |
| `src/Core/Rules/Escalation.php` | `rules/escalation.go` | 2 | todo |
| `src/Core/Rules/RequestedBans.php` | `rules/requested_bans.go` | 2 | todo |
| `src/Core/Rules/Rule.php` | `rules/rule.go` | 2 | todo |
| `src/Core/Rules/TemporaryBans.php` | `rules/temporary_bans.go` | 2 | todo |
| `src/Core/Settings/InvalidSetting.php` | `settings/invalid_setting.go` | 4 | todo |
| `src/Core/Settings/Setting.php` | `settings/setting.go` | 4 | todo |
| `src/Core/Settings/Settings.php` | `settings/settings.go` | 4 | todo |
| `src/Core/Settings/SettingsSchema.php` | `settings/settings_schema.go` | 4 | todo |
| `src/Core/Settings/UnreadableSecret.php` | `settings/unreadable_secret.go` | 4 | todo |
| `src/Core/Storage/EdgeStateValues.php` | `storage/edge_state_values.go` | 4 | todo |
| `src/Core/Storage/InMemoryCounterStore.php` | `storage/in_memory_counter_store.go` | 4 | todo |
| `src/Core/Storage/InMemoryEdgeStateRepository.php` | `storage/in_memory_edge_state_repository.go` | 4 | todo |
| `src/Core/Storage/InMemoryLogRepository.php` | `storage/in_memory_log_repository.go` | 4 | todo |
| `src/Core/Storage/InMemoryRuleRepository.php` | `storage/in_memory_rule_repository.go` | 4 | todo |
| `src/Core/Storage/InMemorySettingsRepository.php` | `storage/in_memory_settings_repository.go` | 4 | todo |
| `src/Core/Storage/Paging.php` | `storage/paging.go` | 4 | todo |
| `src/Core/Storage/Pdo/Database.php` | `storage/sqlstore/database.go` | 4 | todo |
| `src/Core/Storage/Pdo/PdoCounterStore.php` | `storage/sqlstore/pdo_counter_store.go` | 4 | todo |
| `src/Core/Storage/Pdo/PdoEdgeStateRepository.php` | `storage/sqlstore/pdo_edge_state_repository.go` | 4 | todo |
| `src/Core/Storage/Pdo/PdoLogRepository.php` | `storage/sqlstore/pdo_log_repository.go` | 4 | todo |
| `src/Core/Storage/Pdo/PdoRuleRepository.php` | `storage/sqlstore/pdo_rule_repository.go` | 4 | todo |
| `src/Core/Storage/Pdo/PdoSchema.php` | `storage/sqlstore/pdo_schema.go` | 4 | todo |
| `src/Core/Storage/Pdo/PdoSettingsRepository.php` | `storage/sqlstore/pdo_settings_repository.go` | 4 | todo |
| `src/Core/Storage/Pdo/RuleSql.php` | `storage/sqlstore/rule_sql.go` | 4 | todo |
| `src/Core/Storage/Pool.php` | `storage/pool.go` | 4 | todo |
| `src/Core/Storage/SettingValues.php` | `storage/setting_values.go` | 4 | todo |
| `src/Core/Storage/SimpleCache/SimpleCacheCounterStore.php` | `storage/cachestore/counter_store.go` | 4 | todo |
| `tests/ArchTest.php` | `architecture_test.go` (`TestArch*`) | 0 | done |
| `tests/Contracts/CounterStoreContract.php` (18 cases) | `internal/storetest/counter_store.go` (`storetest.CounterStore(t, newStore)`) | 4 | todo |
| `tests/Contracts/EdgeStateRepositoryContract.php` (10 cases) | `internal/storetest/edge_state_repository.go` (`storetest.EdgeStateRepository`) | 4 | todo |
| `tests/Contracts/LogRepositoryContract.php` (6 cases) | `internal/storetest/log_repository.go` (`storetest.LogRepository`) | 4 | todo |
| `tests/Contracts/RuleRepositoryContract.php` (18 cases) | `internal/storetest/rule_repository.go` (`storetest.RuleRepository`) | 4 | todo |
| `tests/Contracts/SettingsRepositoryContract.php` (10 cases) | `internal/storetest/settings_repository.go` (`storetest.SettingsRepository`) | 4 | todo |
| `tests/Core/Access/PermissionsTest.php` | `access/permissions_test.go` | 1 | done |
| `tests/Core/Actions/AllowIpTest.php` | `actions/allow_ip_test.go` | 5 | todo |
| `tests/Core/Actions/ArrangePipelineTest.php` | `actions/arrange_pipeline_test.go` | 5 | todo |
| `tests/Core/Actions/BanIpTest.php` | `actions/ban_ip_test.go` | 5 | todo |
| `tests/Core/Actions/KeepOffEdgeTest.php` | `actions/keep_off_edge_test.go` | 5 | todo |
| `tests/Core/Actions/PruneExpiredTest.php` | `actions/prune_expired_test.go` | 5 | todo |
| `tests/Core/Actions/ResetCountersTest.php` | `actions/reset_counters_test.go` | 5 | todo |
| `tests/Core/Actions/ResolveChallengeTest.php` | `actions/resolve_challenge_test.go` | 5 | todo |
| `tests/Core/Actions/SyncEdgeTest.php` | `actions/sync_edge_test.go` | 5 | todo |
| `tests/Core/Actions/UpdateSettingsTest.php` | `actions/update_settings_test.go` | 5 | todo |
| `tests/Core/Alerts/AlertComposerTest.php` | `alerts/alert_composer_test.go` | 7 | todo |
| `tests/Core/Alerts/AlertTest.php` | `alerts/alert_test.go` | 7 | todo |
| `tests/Core/Alerts/AlertThrottleTest.php` | `alerts/alert_throttle_test.go` | 7 | todo |
| `tests/Core/Alerts/DeferredAlertsTest.php` | `alerts/deferred_alerts_test.go` | 7 | todo |
| `tests/Core/Alerts/SendBanAlertsTest.php` | `alerts/send_ban_alerts_test.go` | 7 | todo |
| `tests/Core/Alerts/SendersTest.php` | `alerts/senders_test.go` | 7 | todo |
| `tests/Core/Alerts/TruncateTest.php` | `alerts/truncate_test.go` | 7 | todo |
| `tests/Core/Auth/TotpTest.php` | `auth/totp_test.go` | 1 | done |
| `tests/Core/Branding/LogoTest.php` | `branding/logo_test.go` (plus `branding/raster_test.go`, header parsing checked against PHP 8.4) | 1 | done |
| `tests/Core/Captcha/HtmlTest.php` | `captcha/html_test.go` | 6 | todo |
| `tests/Core/Captcha/ImageCaptchaTest.php` | `captcha/image_captcha_test.go` | 6 | todo |
| `tests/Core/Captcha/ProofOfWorkCaptchaTest.php` | `captcha/proof_of_work_captcha_test.go` | 6 | todo |
| `tests/Core/Captcha/Psr18FormPosterTest.php` | `captcha/http_form_poster_test.go` | 6 | todo |
| `tests/Core/Captcha/ReCaptchaTest.php` | `captcha/recaptcha_test.go` | 6 | todo |
| `tests/Core/Captcha/SliderCaptchaTest.php` | `captcha/slider_captcha_test.go` | 6 | todo |
| `tests/Core/Clock/FrozenClockTest.php` | `clock/frozen_clock_test.go` | 1 | done |
| `tests/Core/Components/ComponentTest.php` | `components/component_test.go` | 2 | todo |
| `tests/Core/CoverageEdgesTest.php` | `(spread over the packages it covers; see notes)` | 8 | todo |
| `tests/Core/Dispatch/EventDispatcherTest.php` | `dispatch/event_dispatcher_test.go` | 1 | done |
| `tests/Core/Dns/CachedResolverTest.php` | `dns/cached_resolver_test.go` | 1 | done |
| `tests/Core/Dns/SystemResolverTest.php` | `dns/system_resolver_test.go` | 1 | done |
| `tests/Core/Edge/AwsSigV4Test.php` | `edge/aws_sig_v4_test.go` | 7 | todo |
| `tests/Core/Edge/AwsWafIpSetsTest.php` | `edge/aws_waf_ip_sets_test.go` | 7 | todo |
| `tests/Core/Edge/AzureWafPolicyTest.php` | `edge/azure_waf_policy_test.go` | 7 | todo |
| `tests/Core/Edge/CloudflareIpListTest.php` | `edge/cloudflare_ip_list_test.go` | 7 | todo |
| `tests/Core/Edge/DesiredBlocklistTest.php` | `edge/desired_blocklist_test.go` | 7 | todo |
| `tests/Core/Edge/EdgeProvidersTest.php` | `edge/edge_providers_test.go` | 7 | todo |
| `tests/Core/Edge/EdgeSyncTest.php` | `edge/edge_sync_test.go` | 7 | todo |
| `tests/Core/Edge/EdgeValuesTest.php` | `edge/edge_values_test.go` | 7 | todo |
| `tests/Core/Edge/GoogleAddressGroupsTest.php` | `edge/google_address_groups_test.go` | 7 | todo |
| `tests/Core/Edge/Psr18EdgeHttpTest.php` | `edge/http_edge_client_test.go` | 7 | todo |
| `tests/Core/Fakes/ArrayCache.php` | `internal/fakes/array_cache.go` | 1 | done |
| `tests/Core/Fakes/FakeAwsWaf.php` | `internal/fakes/fake_aws_waf.go` | 7 | todo |
| `tests/Core/Fakes/FakeAzure.php` | `internal/fakes/fake_azure.go` | 7 | todo |
| `tests/Core/Fakes/FakeCaptcha.php` | `internal/fakes/fake_captcha.go` | 5 | todo |
| `tests/Core/Fakes/FakeCloudflare.php` | `internal/fakes/fake_cloudflare.go` | 7 | todo |
| `tests/Core/Fakes/FakeEdge.php` | `internal/fakes/fake_edge.go` | 7 | todo |
| `tests/Core/Fakes/FakeFormPoster.php` | `internal/fakes/fake_form_poster.go` | 6 | todo |
| `tests/Core/Fakes/FakeGoogleCloud.php` | `internal/fakes/fake_google_cloud.go` | 7 | todo |
| `tests/Core/Fakes/FakeHttpClient.php` | `internal/fakes/fake_http_client.go` | 6 | todo |
| `tests/Core/Fakes/FakeResolver.php` | `internal/fakes/fake_resolver.go` (`fakes.Resolver`) | 1 | done |
| `tests/Core/Fakes/LogoFiles.php` | `branding/logo_files_test.go` (used by the logo tests only) | 1 | done |
| `tests/Core/Fakes/Pipelines.php` | `internal/fakes/pipelines.go` | 3 | todo |
| `tests/Core/Fakes/ReadCountingRules.php` | `internal/fakes/read_counting_rules.go` | 3 | todo |
| `tests/Core/Fakes/RecordingDispatcher.php` | `internal/fakes/recording_dispatcher.go` | 1 | done |
| `tests/Core/Fakes/RecordingSender.php` | `internal/fakes/recording_sender.go` | 7 | todo |
| `tests/Core/Fakes/ReversingSecretBox.php` | `internal/fakes/reversing_secret_box.go` | 4 | todo |
| `tests/Core/Fakes/ScriptedEdgeHttp.php` | `internal/fakes/scripted_edge_http.go` | 7 | todo |
| `tests/Core/Fakes/TestDatabases.php` | `storage/sqlstore/test_databases_test.go` | 4 | todo |
| `tests/Core/Filters/CookieFilterTest.php` | `inspection/filters/cookie_filter_test.go` | 3 | todo |
| `tests/Core/Filters/FrequencyFilterTest.php` | `inspection/filters/frequency_filter_test.go` | 3 | todo |
| `tests/Core/Filters/MultiSessionFilterTest.php` | `inspection/filters/multi_session_filter_test.go` | 3 | todo |
| `tests/Core/Filters/RefererFilterTest.php` | `inspection/filters/referer_filter_test.go` | 3 | todo |
| `tests/Core/Filters/SessionLimitFilterTest.php` | `inspection/filters/session_limit_filter_test.go` | 3 | todo |
| `tests/Core/FirewallTest.php` | `firewall_test.go` | 5 | todo |
| `tests/Core/Honeypot/TrapFileTest.php` | `honeypot/trap_file_test.go` | 2 | todo |
| `tests/Core/Honeypot/TrapGeneratorTest.php` | `honeypot/trap_generator_test.go` | 2 | todo |
| `tests/Core/Honeypot/TrapSetTest.php` | `honeypot/trap_set_test.go` | 2 | todo |
| `tests/Core/Http/EdgeRangesTest.php` | `httpx/edge_ranges_test.go` | 2 | todo |
| `tests/Core/Http/RequestPathTest.php` | `httpx/request_path_test.go` | 2 | todo |
| `tests/Core/Http/VisitorFactoryTest.php` | `httpx/visitor_factory_test.go` | 2 | todo |
| `tests/Core/Logs/LogEntryTest.php` | `logs/log_entry_test.go` | 4 | todo |
| `tests/Core/Net/HostnameTest.php` | `ipnet/hostname_test.go` | 1 | done |
| `tests/Core/Net/IpAddressTest.php` | `ipnet/ip_address_test.go` | 1 | done |
| `tests/Core/Net/IpRangeTest.php` | `ipnet/ip_range_test.go` | 1 | done |
| `tests/Core/Net/IpSetTest.php` | `ipnet/ip_set_test.go` | 1 | done |
| `tests/Core/Pipeline/OrderJudgeTest.php` | `pipeline/order_judge_test.go` | 3 | todo |
| `tests/Core/Pipeline/PipelineLayoutTest.php` | `pipeline/pipeline_layout_test.go` | 3 | todo |
| `tests/Core/Pipeline/PipelineTrialTest.php` | `pipeline/pipeline_trial_test.go` | 3 | todo |
| `tests/Core/Pipeline/StageDescriptionTest.php` | `inspection/stage_description_test.go` | 2 | todo |
| `tests/Core/PlainPhpAlertsTest.php` | `plain_go_alerts_test.go` | 8 | todo |
| `tests/Core/PlainPhpEdgeTest.php` | `plain_go_edge_test.go` | 8 | todo |
| `tests/Core/PlainPhpSetupTest.php` | `plain_go_setup_test.go` | 8 | todo |
| `tests/Core/Probes/ProbeCatalogueTest.php` | `probes/probe_catalogue_test.go` | 2 | todo |
| `tests/Core/Probes/ProbePatternTest.php` | `probes/probe_pattern_test.go` | 2 | todo |
| `tests/Core/Probes/StaticAppRoutesTest.php` | `probes/static_app_routes_test.go` | 2 | todo |
| `tests/Core/Queries/DashboardTest.php` | `queries/dashboard_test.go` | 4 | todo |
| `tests/Core/ReleaseTest.php` | `release_test.go` | 8 | todo |
| `tests/Core/Rules/HeaderRuleTest.php` | `inspection/checks/header_rule_test.go` | 3 | todo |
| `tests/Core/Rules/HoneypotRuleTest.php` | `inspection/checks/honeypot_rule_test.go` | 3 | todo |
| `tests/Core/Rules/IpRuleTest.php` | `inspection/checks/ip_rule_test.go` | 3 | todo |
| `tests/Core/Rules/ProbeRuleTest.php` | `inspection/checks/probe_rule_test.go` | 3 | todo |
| `tests/Core/Rules/RdnsRuleTest.php` | `inspection/checks/rdns_rule_test.go` | 3 | todo |
| `tests/Core/Rules/RequestedBansTest.php` | `rules/requested_bans_test.go` | 2 | todo |
| `tests/Core/Rules/RuleListRuleTest.php` | `inspection/checks/rule_list_rule_test.go` | 3 | todo |
| `tests/Core/Rules/RuleTest.php` | `rules/rule_test.go` | 2 | todo |
| `tests/Core/Rules/TemporaryBansTest.php` | `rules/temporary_bans_test.go` | 2 | todo |
| `tests/Core/Rules/TripwireTest.php` | `inspection/tripwire_test.go` | 3 | todo |
| `tests/Core/Rules/TrustedBotRuleTest.php` | `inspection/checks/trusted_bot_rule_test.go` | 3 | todo |
| `tests/Core/Rules/UserAgentRuleTest.php` | `inspection/checks/user_agent_rule_test.go` | 3 | todo |
| `tests/Core/Settings/SettingsTest.php` | `settings/settings_test.go` | 4 | todo |
| `tests/Core/Storage/DatabaseTest.php` | `storage/sqlstore/database_test.go` | 4 | todo |
| `tests/Core/Storage/EdgeStateValuesTest.php` | `storage/edge_state_values_test.go` | 4 | todo |
| `tests/Core/Storage/InMemoryCounterStoreTest.php` | `storage/in_memory_counter_store_test.go` | 4 | todo |
| `tests/Core/Storage/InMemoryStoresTest.php` | `storage/in_memory_stores_test.go` | 4 | todo |
| `tests/Core/Storage/PdoStoresTest.php` | `storage/sqlstore/stores_test.go` | 4 | todo |
| `tests/Core/Storage/SimpleCacheCounterStoreTest.php` | `storage/cachestore/counter_store_test.go` | 4 | todo |
| `tests/Core/VisitorTest.php` | `inspection/visitor_test.go` | 2 | todo |
| `tests/Pest.php` | none: it binds the Laravel `TestCase` (out of scope) and `require_once`s `tests/Contracts`; Go imports `internal/storetest` instead | 4 | todo |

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
  to dearest" (`CoverageEdgesTest`, stage 8). Those files' rows stay `todo`
  until the rest of their cases are ported.
- `tests/Core/CoverageEdgesTest.php` covers corner cases of many classes; its
  cases are ported into the test file of each class they exercise, and the
  row is marked done once all of them are.
- `tests/Core/Storage/PdoStoresTest.php` runs against SQLite in PHP (and
  MySQL/PostgreSQL in CI). The stdlib has no SQL driver and the module takes
  no dependencies, so stage 4 decides how the SQL stores are exercised (a
  test-only `database/sql/driver` implementation in this module) and records
  the decision under Deviations.

## Deviations from PHP

Intentional differences, kept up to date as stages land.

| Area | PHP | Go | Why |
| --- | --- | --- | --- |
| Package metadata | `composer.json` (name, license, authors, homepage) | `go.mod` module path, `LICENSE`, `README.md` (name shieldon, MIT, Terry Lin, homepage <https://github.com/terrylinooo/shieldon>) | Go modules have no manifest for metadata |
| Version | `Firewall::VERSION = '3.0.0'`, checked against the last released `CHANGELOG.md` heading by `tests/Core/ReleaseTest.php` | `shieldon.Version` (`0.0.0-dev` until the first release) is the port's own semver, not the PHP version; `release_test.go` (stage 8) checks it against this repository's `CHANGELOG.md` | the port releases on its own schedule |
| User-Agent | `Psr18FormPoster`, `Psr18WebhookPoster` and `Psr18EdgeHttp` set no User-Agent; the PSR-18 client's default is sent | `shieldon.UserAgent()` (`shieldon.go/<version>`) is the placeholder that gives the stage 0 coverage gate a statement to measure; whether outgoing requests send it (instead of Go's default `Go-http-client/1.1`) is decided in stage 6 and recorded here | both are "the client's default"; a named agent helps operators, but it is a visible difference, so it is not promised yet |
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
| Enum behaviour that names other packages | `Role::preset()`, `Role::grant()`, `AlertKind::fromEvent()`, `Dialect::of(PDO)` | `access.Preset`, `access.Grant`; `fromEvent` in `alerts` (stage 7); `of` in `storage/sqlstore` (stage 4) | `enums` must stay a leaf |
| Auth API | static methods of `Totp`, `Base32`, `RecoveryCodes`; `verify()` returns `?int`; `redeem()` returns `?list` | `auth.TOTPSecret`, `TOTPStep`, `TOTPAt`, `TOTPCode`, `VerifyTOTP(secret, code, unix, lastStep *int64) (step, ok, err)`, `TOTPURI`, `EncodeBase32`, `DecodeBase32`, `GenerateRecoveryCodes`, `HashRecoveryCode(s)`, `RedeemRecoveryCode(hashes, code) ([]string, bool)`. Codes, hashes, alphabets and comparisons (constant time) are the same; random characters are drawn by rejection sampling over `crypto/rand` bytes instead of `random_int` | Go naming; same CSPRNG guarantees |
| Case folding and trimming | `strtolower`, `strtoupper` and PCRE `/i` fold ASCII letters only; `trim()` strips only `" \t\n\r\0\x0B"` | the port folds ASCII only and trims that set only, everywhere (`internal/phpstr.Lower` / `Trim`, used by `ipnet`, `auth` and `enums.TrustedEdgeFromName`): `strings.ToLower` would turn the Kelvin sign into "k" and the dotless "ı" into "I", and `strings.TrimSpace` would strip U+00A0, U+0085 and `\f` but keep NUL; the logo's unsafe-SVG patterns run on an ASCII-lower-cased copy instead of RE2's Unicode `(?i)` | parity |
| `Logo` | `getimagesizefromstring()` (header readers in `ext/standard`) and PCRE look-aheads | header readers for PNG, JPEG and WebP ported from PHP's `ext/standard/image.c` (checked against PHP 8.4 on crafted headers in `branding/raster_test.go`); the look-aheads `<!(?!--\|\[CDATA\[)` and `<\?(?!xml\s)` are code (`hasDeclaration`, `hasProcessingInstruction`); `\s` is spelled `[\t\n\v\f\r ]`, PCRE's ASCII set | the stdlib has no WebP decoder and RE2 has no look-around |
