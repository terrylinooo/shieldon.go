# Run-time settings and actions

[All documentation](README.md)

The PHP project's admin panel changes the firewall while the site runs:
bans, allows, limits, the stage order. Its admin panel is a Laravel
feature, but what it calls is Core, and this module ports all of it:
package `actions` does what the panel's buttons do, and package
`settings` holds what the Settings page edits. Build your own admin
pages, CLI or API on top.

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

## Settings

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
