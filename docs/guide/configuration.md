# Configuration

[All documentation](README.md)

Shieldon for Go has no configuration file: each stage, store and option
is a constructor argument or a config struct, so the compiler checks it.
This page lists each stage's options and defaults, then the run-time
settings an admin page of yours can change while the site runs, the
actions that ban and allow addresses, and the visitor-facing pages and
their translations.

## The stages

Every stage takes its options in its constructor; a `Default...Config()`
function returns the PHP project's defaults, which you change field by
field. A stage you do not build costs nothing.

| Stage | Constructor | Options and defaults |
|---|---|---|
| IP rule | `checks.NewIPRule(allow, deny, denyAll)` | Addresses and CIDR ranges, IPv4 and IPv6. The allow list wins; `denyAll` denies everyone not allowed. |
| Rule list | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` nil: never escalate; a pointer to `rules.DefaultEscalation()` bans for good at 10 requests, each at most 5 seconds after the last, a pause of 1,800 seconds starting over. |
| Trusted crawlers | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook and Twitter, impostors denied, 10 lookups a client and 100 in all a minute, verified clients remembered for an hour and impostors for 5 minutes. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: a ban of a day, cross-site requests not banned. See [Honeypot](honeypot.md). |
| Scanner probes | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: a day's ban at the third probe within 10 minutes, cross-site requests not banned. See [Scanner probes](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Fragments of user agents to deny, and whether an empty one is denied. |
| Headers | `checks.NewHeaderRule(deny, require)` | `[]checks.HeaderFragments` to deny, and the header names a request must have. |
| Reverse DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Domains to deny, and whether a client needs a hostname that resolves back. Off in PHP's defaults. |
| Frequency | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` turns every limit off; set `PerSecond`, `PerMinute`, `PerHour` and `PerDay` (`*int`). PHP ships 5, 60, 1,000 and 5,000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, 5 requests without it an hour. See [The JavaScript cookie](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: 10 requests without a `Referer` an hour. |
| Sessions per client | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 sessions an hour per client. |
| Visitors online | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1,000 visitors, each online for 300 seconds after their last request. |

Every filter, the trusted crawlers and the bans that wait for several
requests count an IPv6 client by its network: `IPv6Prefix` in the config
of each filter and of the trusted crawlers, and the last argument of
`rules.NewRequestedBans` for the bans that wait, `/64` by default.

The firewall takes the bans that follow a verdict as options:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` adds a dispatcher ([How it works](how-it-works.md#events)),
and `WithClock` a clock for tests (`clock.NewFrozenAt`).

## Run-time settings

The PHP project's admin panel changes the firewall while the site runs:
bans, allows, limits, the stage order. The panel is a Laravel feature,
but what it calls is Core, and this module ports all of it: package
`settings` holds what the Settings page edits, and package `actions`
does what the panel's buttons do. Build your own admin pages, CLI or API
on top.

`settings.DefaultSchema()` lists every setting the PHP panel edits
(`filters.frequency.per_minute`, `bans.temporary_seconds`,
`rules.ip.allow`, `captcha.driver`, the edge providers' fields, ...),
each typed and bounded. `With` adds settings of your own.
`settings.Resolve` layers the stored values over your static
configuration, and the result is read with typed getters:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- A value the schema refuses returns an `*settings.InvalidSettingError`
  whose `Key` names the setting, wrapping `settings.ErrInvalidSetting`.
- Credentials (the edge providers' secrets) are stored only sealed by a
  `settings.SecretBox`. `settings.NewAESGCMBox` seals with AES-256-GCM
  under a 32-byte key you keep out of the database; `Settings.Secret`
  opens one. A value sealed with another key reads as
  `settings.ErrUnreadableSecret`, never as garbage.
- A PHP and a Go service sharing the settings table cannot open each
  other's credentials: PHP seals with Laravel's encrypter, `AESGCMBox`
  with `aesgcm1:` + AES-256-GCM. Give both a `SecretBox` both can open
  (one that calls the same KMS, say), or keep the credentials in static
  configuration; the plain settings are shared as they are.
- `UpdateSettingsConfig.Check` runs your own check on the settings about
  to be stored, and can refuse them.
- Rebuild the stages from the resolved settings when they change; the
  firewall itself holds no settings.

## Actions

Each action takes its stores in its constructor, dispatches its event
(nil dispatcher for none) and validates its input (errors wrap
`actions.ErrInvalidArgument`):

| Action | What it does | Event |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Bans an address, for good or for a while. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Lifts a ban. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Allows an address past every stage. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Takes an allow back. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Starts a client's counts over. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Checks a CAPTCHA answer and lifts the temporary ban. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Removes expired rules and old logs. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Validates and stores settings. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Stores the stage order and switches, after the order check. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Keeps ranges off the edge lists. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Runs the edge sync and records it. | `EdgeSynced` |

A manual ban is never lifted by a CAPTCHA, and with or without an expiry
it is pushed to the [edge firewalls](edge-firewalls.md).

## Pages and translations

The [middleware](middleware.md#the-pages) writes the block page (403, or
503 for a queue) and the challenge page with `middleware.DefaultRender`,
plain English pages. For your site's look and languages:

- `Options.Render` takes a `middleware.RenderFunc` that writes the pages
  with your own templates, from a `middleware.Page`.
- `Options.FormOptions` returns, per request, the CAPTCHA's language
  (`Locale`, such as `zh_TW`), the page's CSP nonce and the CAPTCHA's
  texts by key (`image.label`, `pow.working`, `slider.hint`, ...); a
  missing key falls back to the driver's English. The same language and
  nonce are passed to the page.
- [Alerts](alerts.md#wording) take their wording from
  `alerts.ComposerConfig.Messages` or `MessagesFunc`.

## See also

- [How it works](how-it-works.md): what each stage decides.
- [Rule components](rule-components.md): the stage order at run time.
- [Extending](extending.md#your-own-settings): settings of your own.
