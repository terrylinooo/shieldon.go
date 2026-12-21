# 扩展开发 {#extending}

[全部文档](README.md)

Shieldon 在几个明确的扩展点上支持扩展开发。本页介绍如何编写自己的阶段并为顺序检查提供描述、如何在阶段中请求封禁、如何添加验证码驱动、如何添加设置，以及如何替换存储与告警渠道。

## 自定义阶段 {#your-own-stage}

实现 `inspection.Stage`（只有一个方法 `Inspect`），并将它与其他阶段一起传给 `inspection.NewInspectionPipeline`。如果该阶段按访客计数，还应实现 `inspection.Resettable`，这样访客通过验证码后计数会重新开始。将其裁决的原因设为 `enums.ReasonCustomRule`，并在详情中注明命中了哪条规则。这样日志中两项信息都会记录，而内置原因则继续留给内置阶段使用。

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

返回 `nil, nil` 表示交由下一个阶段判断。只有在出现故障时才返回错误，例如存储出错、查询失败或上下文已结束。错误会中止检查管道，中间件随即返回 503。如果没有任何阶段做出裁决，检查管道的裁决为 `inspection.Undecided()`，其操作为允许。因此请用 `IsAllowed()` 或其 `Action()` 判断裁决，切勿将它与你自己构造的裁决进行比较。请通过 `NormalizedPath()` 读取路径，该路径已解码，且 `//`、`.` 和 `..` 均已处理，这样 `/x/../wp-login.php` 之类的路径就无法蒙混过关。

普通阶段在[布局](rule-components.md)中以其类型名（`inspection.TypeName`）显示，可以在布局中调整位置或关闭，并且永远不会受到顺序检查的评判。

### 描述你的阶段 {#describing-your-stage}

如果要为阶段提供 id、名称、描述、选项及其可能做出的裁决，请改为实现 `inspection.DescribedStage`。`Describe` 不得读取其接收者，这样即使阶段已关闭、尚未构建，也能获得它的描述。已保存的顺序通过 id 引用阶段。id 须以小写字母开头，后接小写字母、数字、`_`、`.` 和 `-`，最长 64 个字符。因此 id 一经发布就请保持不变。[顺序检查](rule-components.md#the-order-check)会根据阶段的类别、裁决和开销对其进行评判。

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

系统会依据描述中的承诺行事。`Verdicts` 必须列出 `Inspect` 可能返回的所有操作。`enums.StageCostMemory` 则承诺 `Inspect` 只读取请求且没有任何副作用，即不访问存储、不使用计数器、不访问网络，因为[试运行（dry run）](rule-components.md#try-a-request)会用一个虚构的请求来执行它。`Settings` 列出作为该阶段选项的设置键前缀，请将这些设置添加到[你的 Schema](#your-own-settings) 中。`inspection.NewStageDescription` 会检查描述是否有效，并返回无效描述将会引发的错误。

### 请求封禁 {#asking-for-a-ban}

阶段可以像蜜罐和扫描器探测那样，请求防火墙封禁当前访客。做法是返回一个附带 `inspection.BanRequest` 的拒绝裁决，并在描述中设置 `Bans: true`。这样，如果该阶段排在某个会放行访客的阶段之前，顺序检查就会发出警告。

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

`inspection.BanForGood()` 表示永久封禁。防火墙通过你以 `shieldon.WithRequestedBans` 传入的 `rules.RequestedBans` 保存该封禁。如果配置了计数器存储，它还会统计封禁生效前需要等待的请求次数。内部地址永远不会被封禁。该封禁会以 `stage_ban` 发出[告警](alerts.md)，永久封禁还会推送至[边缘防火墙](edge-firewalls.md)。

## 自定义验证码 {#your-own-captcha}

实现 `captcha.Captcha` 接口：

- `Form(ctx, visitor, options)` 返回放入质询表单的字段和脚本，所有值都必须经过转义。
- `Verify(ctx, visitor, input)` 判断提交的字段是否通过验证。任何错误都视为验证失败，绝不能视为通过。

两次调用之间不要保存任何状态，因为表单和答案可能会到达不同的服务器。通过 `Options.Captcha` 将驱动交给中间件。

如果驱动的表单需要样式，还需实现 `captcha.HasStyles`。中间件会将这些样式连同 CSP nonce 一起放入页面的 `<head>` 中，详见[中间件](middleware.md#the-pages)。驱动的文案请通过 `options.TextOr(key, def)` 获取，并将键放在驱动专属的前缀下，以便页面对其进行翻译。

## 自定义设置 {#your-own-settings}

将你自己的设置添加到 Schema 中，即可在运行时编辑这些设置，并像 Shieldon 自带的设置一样进行校验：

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` 可以为整数指定最小值与最大值，为字符串指定匹配模式，或者指定一组可选值。

## 其他存储与渠道 {#other-stores-and-channels}

- 每种存储都是一个接口：`rules.RuleRepository`、`contracts.CounterStore`、`logs.Repository`、`contracts.SettingsRepository`、`edge.StateRepository` 和 `components.Repository`。实现其中某个接口，即可将对应的状态保存到别处。[存储](storage.md)一页列出了内置的实现。`cachestore.NewCounterStore` 可接收任意 `contracts.Cache`（提供 `Get`、带 TTL 的 `Set` 和 `Delete`），这通常比自己实现计数器存储省事得多。
- 如果要添加其他告警渠道，请实现 `alerts.Sender`，并以 `alerts.Channel{Name: "...", Sender: ...}` 的形式传给 `alerts.NewChannels`。如果要通过其他 HTTP 客户端发送告警，请实现 `alerts.WebhookPoster`。详见[告警](alerts.md#channels)。
- 事件（`events` 包）可以发送给任意 `contracts.EventDispatcher`，内置的实现是 `dispatch.New`。详见[工作原理](how-it-works.md#events)。

## 延伸阅读 {#see-also}

- [工作原理](how-it-works.md)：你的阶段将加入的检查管道。
- [规则组件](rule-components.md)：顺序检查与试运行。
- [不使用中间件](without-middleware.md)：自行根据裁决采取相应处理。
