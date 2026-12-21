# Rule components

[All documentation](README.md)

The PHP project's admin panel has a **Rule components** page: it orders
the inspection stages, switches them on and off, judges every order
before it is saved, builds components without code, and tries a sample
request. The panel is not ported, but everything it works with is, in
package `pipeline` (the layout, the order check, the dry run) and package
`components` (the components). This page shows how to use them from an
admin page, a CLI or a deploy check of your own. For the stages
themselves, see [How it works](how-it-works.md).

## Where the order comes from

Your code builds the stages, in the order you want by default. A
`pipeline.Layout` adds what is stored over that at run time, in three
settings that hold only what differs from your code:

- `pipeline.order` (`pipeline.SettingOrder`): the order, stored only once
  it differs from the default.
- `pipeline.enabled` and `pipeline.disabled` (`SettingEnabled`,
  `SettingDisabled`): the stages switched on, or off, against their
  default. A stage never switched keeps following your code.

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

This prints every stage, those your code leaves out switched off, each
after the built-in stage before it in the default order:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- With nothing stored, the configured stages run in their order.
- A stored order is kept. A stage added since is placed after the stage
  before it in the default order; a stage that is gone is left out and
  listed by `layout.Unknown()`.
- A stage in `pipeline.disabled` is off, one in `pipeline.enabled` is on,
  and any other is on when your code configures it.

Read the stored values with your settings' `Strings` getter into a
`pipeline.Stored`, and build the pipeline from the stages switched on:

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

A stage switched on that your code did not build (a built-in left out of
`configured`) has to be built there too; `entry.TypeName` says which.
`layout.Reset()` is the layout your code gives on its own, and
`layout.ToSettings()` the settings that store a layout.

## The order check

`pipeline.Judge(layout, temporaryBans)` judges an order before it is
stored. An order with an error should be refused; a warning is shown and
let through. Only stages that say what they are
([`inspection.DescribedStage`](extending.md#describing-your-stage)) are
judged.

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

Some rules apply to any stage, from what it says it does:

| Finding | Kind | Why |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: a stage that can allow runs below a filter | error for Shieldon's own stages, warning for a component or a stage of yours | The visitor it lets through is counted, and may be challenged, first. |
| `deny_after_filter`: a stage that denies or challenges (not a filter, and that cannot allow) runs below a filter | warning | The request is counted first, and the filter may challenge or ban it instead. |
| `costly_before_cheap`: a DNS lookup that cannot allow runs before a cheaper stage that denies | warning | The request the cheap stage would deny costs a lookup. |
| `nothing_enabled`: every stage is off | warning | Every request is let through. |

Others guard what an administrator expects of Shieldon's own stages, by
their id:

| Finding | Kind | Why |
|---|---|---|
| `manual_rules_shadowed`: the stored rules (`rule_list`) run below a stage that blocks (not a filter), other than the IP rule | error | An allowed address can still be blocked. |
| `bans_skipped`, `custom_bans_skipped`: a stage that can allow, other than the IP rule, runs above the stored rules | error for the trusted crawlers, warning for a component or a stage of yours | Who it lets in skips the manual and temporary bans. |
| `allow_list_shadowed`: the IP rule (`ip`) runs below a stage that blocks, other than the stored rules | error | Its allow list no longer wins. |
| `bans_over_allow_list`: the stored rules run above the IP rule | warning | A ban wins over the IP allow list. |
| `custom_allow_before_ip`: a component or a stage of yours that can allow runs above the IP rule | warning | Who it lets in skips the IP deny list. |
| `crawlers_blocked`: a stage that blocks (not a filter), other than the IP rule, the stored rules and a stage that asks for bans, runs above the trusted crawlers | warning | A real search engine it matches is blocked before it is verified. |
| `ban_before_allow`: a stage that asks for bans (the honeypot, the scanner probes) runs above a stage that can allow, other than the IP rule and the stored rules | warning | Whoever that stage would let in, such as a trusted crawler, is banned instead. |
| `session_limit_unguarded`: the online limit runs without the frequency filter above it | warning | A bot dropping its cookie takes a seat on every request. |
| `stored_rules_off`: the stored rules are off while temporary bans are on | warning | Bans are stored and nothing acts on them. |

The warnings that loosen the firewall (`custom_bans_skipped`,
`custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`) report
`NeedsConfirmation()` on their `enums.OrderProblem`: the PHP panel asks
for the password again before it saves them, and an admin page of yours
should ask for a confirmation too.

So keep the [honeypot](honeypot.md) and the
[scanner probes](scanner-probes.md#hits-that-do-not-ban) below the IP
rule, the stored rules and the trusted crawlers, as they are by default.

## Saving an order

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)`
judges the new order and stores it through an `actions.UpdateSettings`
([Configuration](configuration.md#run-time-settings)), and returns the
layout now in force with the warnings. An order with an error returns a
`*pipeline.RefusedError` listing every finding; one that does not name
every stage once returns an error wrapping `pipeline.ErrInvalidArgument`.
The action dispatches `events.SettingsUpdated`, so a listener of yours
can rebuild the pipeline.

Two people saving at once could together store what neither check would
allow: run `Arrange` under a lock of your own (a database or a Redis
lock) when several admins or servers can save at the same time.

## Components built without code

A component is a stage built from data: a name, what it is for, one to
20 conditions, whether a request must meet all of them or any, and what
to do with it (allow, deny or challenge). A condition reads the path, the
method, a header (is sent, is, contains), the user agent (contains, is)
or the address (in an IPv4 or IPv6 range), and can be negated.

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- `components.FromValues` reads a component from decoded JSON, as an
  admin form posts it, and returns an `*components.InvalidComponentError`
  naming the field at fault (`conditions.2.value`).
- Keep components in a store of yours that implements
  `components.Repository`; the module ships no table for them. Pass them
  to `pipeline.Arrange` as its third argument, as entries with
  `Source: enums.StageSourcePanel` and their `Component`, so they can be
  ordered and switched like any stage. A new component starts switched
  off.
- A request a component blocks is logged with the reason `custom_rule`
  and the component's name as the detail.

### How a path is matched

- A request's path is read two ways: as a router matches it
  (`Visitor.RouterPath`) and resolved (`Visitor.NormalizedPath`), with
  `//`, `.` and `..` collapsed. A component that denies or challenges
  matches when its conditions hold on either reading, so `/x/../admin` is
  still blocked by a deny on `/admin`; one that allows matches only when
  they hold on both, so `/x/../webhooks` cannot borrow an allow written
  for `/webhooks`. A negated path condition follows the same rule.
- A condition's path is written resolved (`%`-escapes, `//`, `.`, `..`
  and a trailing `/` are refused).
- "Is" compares the whole path; "starts with" stops at a segment, so
  `/webhooks` matches `/webhooks` and `/webhooks/github` but not
  `/webhooksevil`; a pattern's `*` stands for any run of characters,
  `/` included.
- A method of `GET` also matches `HEAD`.

There are no regular expressions, so a condition cannot be made slow; a
pattern holds at most 8 `*`.

Components cannot read the query string or the body (a `Visitor` holds
neither). For anything a condition cannot express, write a
[stage of your own](extending.md#your-own-stage).

## Try a request

`pipeline.NewTrial` runs a sample request through a layout and says which
stage would decide it and why:

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

With a user agent rule denying `curl`, this prints
`user_agent deny [rule_list]`. Only the stages checked in memory run (the
IP, user agent and header rules, the honeypot, the probes and the
components): the stored rules, the trusted crawlers, the reverse DNS rule
and the filters are skipped, so a try counts, stores and looks up
nothing. `result.Skipped` lists those skipped before the decision, since
a real request could have been decided there.

## See also

- [How it works](how-it-works.md): the stages and their verdicts.
- [Extending](extending.md): stages of your own, which the order check
  judges once they describe themselves.
