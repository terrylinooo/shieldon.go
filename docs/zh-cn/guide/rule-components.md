# 规则组件 {#rule-components}

[全部文档](README.md)

PHP 版项目的管理面板中有一个**规则组件**页面：它可以调整检查阶段的顺序、开启或关闭各个阶段、在保存前对每种顺序进行检查、无需代码即可创建组件，还能试运行一个示例请求。Go 移植版没有移植该面板，但面板所用的一切功能都已移植，分别位于 `pipeline` 包（布局、顺序检查、试运行（dry run））和 `components` 包（组件）中。本页介绍如何在你自己的管理页面、命令行工具或部署检查中使用它们。关于阶段本身，请参阅[工作原理](how-it-works.md)。

## 顺序从何而来 {#where-the-order-comes-from}

阶段由你的代码构建，默认按你在代码中设定的顺序排列。`pipeline.Layout` 会在运行时将已存储的内容叠加其上，这些内容保存在三项设置中，且只记录与代码不同的部分：

- `pipeline.order`（`pipeline.SettingOrder`）：阶段顺序，仅在与默认顺序不同时才会存储。
- `pipeline.enabled` 和 `pipeline.disabled`（`SettingEnabled`、`SettingDisabled`）：相对于默认状态被开启或关闭的阶段。从未切换过的阶段继续遵循代码中的设置。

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

这会列出所有阶段：代码中未包含的阶段显示为关闭，且每个阶段都排在默认顺序中位于其前面的内置阶段之后：

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- 没有任何存储值时，已配置的阶段按其配置顺序运行。
- 已存储的顺序会被保留。此后新增的阶段会排在默认顺序中位于其前面的阶段之后；已不存在的阶段会被忽略，并通过 `layout.Unknown()` 列出。
- 位于 `pipeline.disabled` 中的阶段处于关闭状态，位于 `pipeline.enabled` 中的阶段处于开启状态，其余阶段只要在代码中已配置就处于开启状态。

使用设置的 `Strings` 读取方法将存储的值读入 `pipeline.Stored`，然后用已开启的阶段构建检查管道：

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

如果某个已开启的阶段并未由你的代码构建（即未包含在 `configured` 中的内置阶段），也需要在此处构建它；具体是哪个阶段由 `entry.TypeName` 指明。`layout.Reset()` 返回仅由代码决定的布局，`layout.ToSettings()` 则返回用于存储某个布局的设置。

## 顺序检查 {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` 会在存储之前检查一种顺序。存在错误的顺序应当拒绝保存；警告则会显示出来，但允许保存。只有声明了自身用途的阶段（[`inspection.DescribedStage`](extending.md#describing-your-stage)）才会参与检查。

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

有些规则适用于任何阶段，依据是该阶段声明的行为：

| 检查项 | 级别 | 原因 |
|---|---|---|
| `allow_after_filter`、`custom_allow_after_filter`：可以允许请求的阶段位于某个过滤器之后 | Shieldon 自带阶段为错误；组件或自定义阶段为警告 | 它放行的访客会先被计数，并可能先被质询。 |
| `deny_after_filter`：会拒绝或质询请求的阶段（非过滤器，且不能允许请求）位于某个过滤器之后 | 警告 | 请求会先被计数，过滤器可能会抢先对其质询或封禁。 |
| `costly_before_cheap`：不能允许请求的 DNS 查询阶段位于开销更低的拒绝阶段之前 | 警告 | 本可由低开销阶段拒绝的请求会白白耗费一次查询。 |
| `nothing_enabled`：所有阶段均已关闭 | 警告 | 所有请求都会被放行。 |

另一些规则按阶段 ID 保障管理员对 Shieldon 自带阶段的预期：

| 检查项 | 级别 | 原因 |
|---|---|---|
| `manual_rules_shadowed`：存储规则（`rule_list`）位于除 IP 规则以外的某个拦截阶段（非过滤器）之后 | 错误 | 已被允许的地址仍可能被拦截。 |
| `bans_skipped`、`custom_bans_skipped`：除 IP 规则以外的某个可以允许请求的阶段位于存储规则之前 | 可信爬虫为错误；组件或自定义阶段为警告 | 它放行的访客会绕过手动封禁和临时封禁。 |
| `allow_list_shadowed`：IP 规则（`ip`）位于除存储规则以外的某个拦截阶段之后 | 错误 | 其允许列表将不再优先生效。 |
| `bans_over_allow_list`：存储规则位于 IP 规则之前 | 警告 | 封禁会优先于 IP 允许列表生效。 |
| `custom_allow_before_ip`：可以允许请求的组件或自定义阶段位于 IP 规则之前 | 警告 | 它放行的访客会绕过 IP 拒绝列表。 |
| `crawlers_blocked`：除 IP 规则、存储规则和会请求封禁的阶段以外，某个拦截阶段（非过滤器）位于可信爬虫之前 | 警告 | 被它匹配到的真实搜索引擎会在验证之前就被拦截。 |
| `ban_before_allow`：会请求封禁的阶段（蜜罐、扫描器探测）位于除 IP 规则和存储规则以外的某个可以允许请求的阶段之前 | 警告 | 本应由该阶段放行的访客（例如可信爬虫）反而会被封禁。 |
| `session_limit_unguarded`：在线人数限制之前没有频率过滤器 | 警告 | 丢弃 Cookie 的机器人每次请求都会占用一个名额。 |
| `stored_rules_off`：存储规则已关闭，而临时封禁仍处于开启状态 | 警告 | 封禁会被存储，却不会产生任何作用。 |

会削弱防火墙防护的警告（`custom_bans_skipped`、`custom_allow_before_ip`、`stored_rules_off`、`nothing_enabled`）会在其 `enums.OrderProblem` 上报告 `NeedsConfirmation()`：PHP 版面板在保存这类顺序前会要求再次输入密码，你自己的管理页面也应要求用户确认。

因此，请像默认配置那样，将[蜜罐](honeypot.md)和[扫描器探测](scanner-probes.md#hits-that-do-not-ban)放在 IP 规则、存储规则和可信爬虫之后。

## 保存顺序 {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` 会检查新的顺序，通过 `actions.UpdateSettings`（[配置](configuration.md#run-time-settings)）将其存储，并返回当前生效的布局及警告。存在错误的顺序会返回一个列出所有检查结果的 `*pipeline.RefusedError`；未将每个阶段恰好列出一次的顺序会返回一个包装了 `pipeline.ErrInvalidArgument` 的错误。该运行时操作会派发 `events.SettingsUpdated` 事件，因此你可以通过监听器重新构建检查管道。

两个人同时保存时，可能会共同存储出任何一方单独检查都不会允许的结果：当多名管理员或多台服务器可能同时保存时，请在你自己的锁（数据库锁或 Redis 锁）保护下运行 `Arrange`。

## 无需代码创建的组件 {#components-built-without-code}

组件是由数据构建的阶段，包括：名称、用途说明、1 到 20 个条件、请求需满足全部条件还是任一条件，以及对请求的处理方式（允许、拒绝或质询）。条件可以读取路径、请求方法、请求头（已发送、等于、包含）、User-Agent（包含、等于）或地址（位于某个 IPv4 或 IPv6 网段内），并且可以取反。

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

- `components.FromValues` 从解码后的 JSON（即管理表单提交的格式）中读取组件，出错时返回一个 `*components.InvalidComponentError`，并指明出错的字段（如 `conditions.2.value`）。
- 请将组件保存在你自己实现了 `components.Repository` 的存储中；该模块没有为组件提供数据表。将组件作为 `pipeline.Arrange` 的第三个参数传入，每项为设置了 `Source: enums.StageSourcePanel` 及其 `Component` 的条目，这样它们就能像其他阶段一样调整顺序和开关。新组件默认处于关闭状态。
- 被组件拦截的请求会以 `custom_rule` 为原因记录到日志中，并以组件名称作为详细信息。

### 路径如何匹配 {#how-a-path-is-matched}

- 请求路径会以两种方式读取：按路由器匹配的方式（`Visitor.RouterPath`），以及解析后的方式（`Visitor.NormalizedPath`），后者会合并 `//`、`.` 和 `..`。拒绝或质询类组件只要其条件在任一种读取方式下成立即视为匹配，因此 `/x/../admin` 仍会被针对 `/admin` 的拒绝组件拦截；允许类组件则只有在两种读取方式下条件都成立时才视为匹配，因此 `/x/../webhooks` 无法借用为 `/webhooks` 编写的允许规则。取反的路径条件遵循同样的规则。
- 条件中的路径须以解析后的形式书写（不接受 `%` 转义、`//`、`.`、`..` 以及末尾的 `/`）。
- “等于”比较整个路径；“以……开头”按路径段为界进行匹配，因此 `/webhooks` 能匹配 `/webhooks` 和 `/webhooks/github`，但不能匹配 `/webhooksevil`；模式中的 `*` 代表任意长度的字符序列，包括 `/`。
- 请求方法 `GET` 同样会匹配 `HEAD`。

组件不支持正则表达式，因此条件不会导致匹配变慢；每个模式最多包含 8 个 `*`。

组件无法读取查询字符串或请求体（`Visitor` 中不包含这两者）。对于条件无法表达的逻辑，请编写[自定义阶段](extending.md#your-own-stage)。

## 试运行请求 {#try-a-request}

`pipeline.NewTrial` 会让一个示例请求经过某个布局，并告诉你哪个阶段会对它做出裁决以及原因：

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

如果有一条拒绝 `curl` 的 User-Agent 规则，上述代码会输出 `user_agent deny [rule_list]`。只有在内存中完成检查的阶段才会运行（IP 规则、User-Agent 规则、请求头规则、蜜罐、扫描器探测和组件）：存储规则、可信爬虫、反向 DNS 规则和过滤器都会被跳过，因此试运行不会进行任何计数、存储或查询。`result.Skipped` 会列出在做出裁决之前被跳过的阶段，因为真实请求有可能在这些阶段就已被裁决。

## 延伸阅读 {#see-also}

- [工作原理](how-it-works.md)：各个阶段及其裁决。
- [扩展开发](extending.md)：自定义阶段；声明自身用途后，它们同样会接受顺序检查。
