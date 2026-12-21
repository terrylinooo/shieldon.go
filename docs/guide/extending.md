# Extending

[All documentation](README.md)

Shieldon is built to be extended at a few well-known points. This page
covers writing a stage of your own and describing it for the order
check, asking for a ban from a stage, adding a CAPTCHA driver, adding
settings, and replacing the stores and the alert channels.

## Your own stage

Implement `inspection.Stage` (one method, `Inspect`) and pass it to
`inspection.NewInspectionPipeline` with the others. Implement
`inspection.Resettable` too if it counts per visitor, so a solved CAPTCHA
starts its count over. Give its verdicts `enums.ReasonCustomRule` and say
which rule matched in the detail: your logs get both, and the built-in
reasons stay for the built-in stages.

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

Return `nil, nil` to let the next stage decide, and an error only when
something failed (a store, a lookup, a done context): the error stops the
pipeline, and the middleware answers 503. When no stage decides, the
pipeline's verdict is `inspection.Undecided()`, whose action is allow:
test a verdict with `IsAllowed()` or its `Action()`, never by comparing
it with a verdict of your own. Read the path with `NormalizedPath()`
(decoded, `//`, `.` and `..` resolved) so `/x/../wp-login.php` cannot
slip past.

A plain stage shows under its type name (`inspection.TypeName`) in a
[layout](rule-components.md), can be moved and switched off there, and is
never judged by the order check.

### Describing your stage

To give it an id, a name, a description, its options and what it
decides, implement `inspection.DescribedStage` instead: `Describe` must
not read its receiver, so a stage that is switched off is described
without being built. The id is what a stored order names (a lowercase
letter, then lowercase letters, digits, `_`, `.` and `-`, at most 64), so keep it
once released; the [order check](rule-components.md#the-order-check)
judges the stage by its kind, verdicts and cost.

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

What the description promises is relied on: `Verdicts` lists every
action `Inspect` can return, and `enums.StageCostMemory` promises that
`Inspect` reads the request only and has no side effect (no store, no
counter, no network), because the [dry run](rule-components.md#try-a-request)
then runs it on a made-up request. `Settings` lists the key prefixes of
the settings that are its options (add them to
[your schema](#your-own-settings)). `inspection.NewStageDescription`
checks a description and returns the error a bad one would cause.

### Asking for a ban

A stage can ask the firewall to ban the visitor, as the honeypot and the
scanner probes do: return a deny with an `inspection.BanRequest`, and
describe the stage with `Bans: true` so the order check warns when it
runs above a stage that lets visitors through.

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` bans for good. The firewall stores the ban
through the `rules.RequestedBans` you pass with
`shieldon.WithRequestedBans`; with a counter store, it counts the
requests a ban waits for. An internal address is never banned. The ban is
[alerted](alerts.md) as `stage_ban`; a ban for good is pushed to the
[edge firewalls](edge-firewalls.md).

## Your own CAPTCHA

Implement `captcha.Captcha`: `Form(ctx, visitor, options)` returns the
fields and scripts that go inside the challenge form, every value
escaped, and `Verify(ctx, visitor, input)` reports whether the posted
fields solve it; any error is a failure, never a pass. Keep no state
between the two calls, since the form and the answer may reach different
servers. Give the driver to the middleware as `Options.Captcha`.

A driver whose form needs styles also implements `captcha.HasStyles`; the
middleware puts them in the page's `<head>` with the CSP nonce (see
[The middleware](middleware.md#the-pages)). Use `options.TextOr(key, def)`
for its texts, with keys under a prefix of its own, so a page can
translate them.

## Your own settings

Add your own settings to the schema to make them editable at run time,
validated like Shieldon's:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` takes a minimum and a maximum for an integer, a
pattern for strings, or a list of choices.

## Other stores and channels

- Each store is an interface: `rules.RuleRepository`,
  `contracts.CounterStore`, `logs.Repository`,
  `contracts.SettingsRepository`, `edge.StateRepository` and
  `components.Repository`. Implement one to keep that state elsewhere;
  [Storage](storage.md) lists the shipped ones. `cachestore.NewCounterStore`
  takes any `contracts.Cache` (`Get`, `Set` with a TTL, `Delete`), which
  is usually less work than a counter store of your own.
- For another alert channel, implement `alerts.Sender` and pass it to
  `alerts.NewChannels` as an `alerts.Channel{Name: "...", Sender: ...}`;
  to post through another HTTP client, implement
  `alerts.WebhookPoster`. See [Alerts](alerts.md#channels).
- The events (package `events`) go to any `contracts.EventDispatcher`;
  `dispatch.New` is the shipped one. See
  [How it works](how-it-works.md#events).

## See also

- [How it works](how-it-works.md): the pipeline your stage joins.
- [Rule components](rule-components.md): the order check and the dry run.
- [Without the middleware](without-middleware.md): acting on the verdict
  yourself.
