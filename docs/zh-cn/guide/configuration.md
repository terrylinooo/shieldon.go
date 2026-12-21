# 配置 {#configuration}

[全部文档](README.md)

Shieldon for Go 没有配置文件：每个阶段、存储和选项都以构造函数参数或配置结构体的形式提供，因此由编译器负责检查。本页列出各阶段的选项及默认值，接着介绍运行时设置（你自己的管理页面可在站点运行期间修改这些设置）、用于封禁与允许地址的运行时操作，以及面向访客的页面及其翻译。

## 各阶段 {#the-stages}

每个阶段都通过构造函数接收选项。`Default...Config()` 函数返回 PHP 版项目的默认值，你可以在此基础上逐个字段修改。未构建的阶段不会带来任何开销。

| 阶段 | 构造函数 | 选项与默认值 |
|---|---|---|
| IP 规则 | `checks.NewIPRule(allow, deny, denyAll)` | 地址与 CIDR 网段，支持 IPv4 和 IPv6。允许列表优先；`denyAll` 会拒绝所有未被允许的地址。 |
| 规则列表 | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` 为 nil 时从不升级封禁。若传入指向 `rules.DefaultEscalation()` 的指针，则在连续 10 次请求、且每次与上一次间隔不超过 5 秒时永久封禁；停顿 1,800 秒后重新计数。 |
| 可信爬虫 | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`：覆盖 Google、Bing、Yahoo、Yandex、Facebook 和 Twitter，冒充者会被拒绝。每分钟每个客户端最多 10 次查询，全局最多 100 次。已验证的客户端缓存一小时，冒充者缓存 5 分钟。 |
| 蜜罐 | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`：封禁一天，不封禁跨站请求。请参阅[蜜罐](honeypot.md)。 |
| 扫描器探测 | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`：10 分钟内出现第三次探测时封禁一天，不封禁跨站请求。请参阅[扫描器探测](scanner-probes.md)。 |
| User-Agent | `checks.NewUserAgentRule(deny, denyEmpty)` | 要拒绝的 User-Agent 片段，以及是否拒绝空 User-Agent。 |
| 请求头 | `checks.NewHeaderRule(deny, require)` | 要拒绝的 `[]checks.HeaderFragments`，以及请求必须携带的请求头名称。 |
| 反向 DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | 要拒绝的域名，以及是否要求客户端拥有能正向解析回原地址的主机名。PHP 版默认关闭。 |
| 频率 | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` 会关闭所有限制，请自行设置 `PerSecond`、`PerMinute`、`PerHour` 和 `PerDay`（`*int`）。PHP 版的默认值分别为 5、60、1,000 和 5,000。 |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`：Cookie 为 `ssjd=1`，每小时最多允许 5 次不带该 Cookie 的请求。请参阅 [JavaScript Cookie](javascript-cookie.md)。 |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`：每小时最多允许 10 次不带 `Referer` 的请求。 |
| 单客户端会话数 | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`：每个客户端每小时最多 5 个会话。 |
| 在线访客数 | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`：最多 1,000 名访客，每名访客在最后一次请求后的 300 秒内视为在线。 |

所有过滤器、可信爬虫，以及需要累计多次请求才会触发的封禁，都按所属网络识别 IPv6 客户端。过滤器和可信爬虫通过各自配置中的 `IPv6Prefix` 设置这一网络范围；需要累计请求的封禁则通过 `rules.NewRequestedBans` 的最后一个参数设置。默认值均为 `/64`。

防火墙以选项的形式接收裁决之后执行的封禁：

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

`WithEvents` 用于添加事件分发器（参阅[工作原理](how-it-works.md#events)），`WithClock` 用于在测试中注入时钟（`clock.NewFrozenAt`）。

## 运行时设置 {#run-time-settings}

PHP 版项目的管理面板可以在站点运行期间修改防火墙的封禁、允许、限制以及阶段顺序。管理面板本身是 Laravel 功能，但它调用的是 Core，而本模块完整移植了这部分逻辑：`settings` 包负责保存 Settings 页面所编辑的内容，`actions` 包负责实现面板中各个按钮的功能。你可以在此基础上构建自己的管理页面、CLI 或 API。

`settings.DefaultSchema()` 列出了 PHP 面板可编辑的全部设置（`filters.frequency.per_minute`、`bans.temporary_seconds`、`rules.ip.allow`、`captcha.driver`、各边缘服务商的字段等），每项设置都有明确的类型和取值范围。`With` 可用于添加你自己的设置。`settings.Resolve` 会将已存储的值叠加到你的静态配置之上，结果通过带类型的 getter 读取：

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

- 未通过 Schema 校验的值会返回 `*settings.InvalidSettingError`，其 `Key` 字段指明出错的设置，该错误包装了 `settings.ErrInvalidSetting`。
- 凭据（各边缘服务商的密钥）只会以经 `settings.SecretBox` 密封后的形式存储。`settings.NewAESGCMBox` 使用 AES-256-GCM 进行密封，所用的 32 字节密钥需存放在数据库之外；`Settings.Secret` 用于解封。用其他密钥密封的值会读取为 `settings.ErrUnreadableSecret`，而不会返回乱码。
- 共享同一张设置表的 PHP 服务与 Go 服务无法打开对方的凭据：PHP 使用 Laravel 的加密器进行密封，`AESGCMBox` 使用的则是 `aesgcm1:` + AES-256-GCM。解决办法有两种：为两者提供一个双方都能打开的 `SecretBox`（例如调用同一个 KMS 的实现），或者将凭据保存在静态配置中。普通设置可以直接共享。
- `UpdateSettingsConfig.Check` 会对即将存储的设置执行你自定义的检查，并可以拒绝这些设置。
- 设置发生变化时，请根据解析后的设置重新构建各阶段；防火墙本身不保存任何设置。

## 运行时操作 {#actions}

每个运行时操作都通过构造函数接收所需的存储，执行时分发对应的事件（传入 nil 分发器则不分发），并校验输入（返回的错误会包装 `actions.ErrInvalidArgument`）：

| 运行时操作 | 作用 | 事件 |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`、`.BanFor(ctx, ip, seconds)` | 永久封禁某个地址，或封禁一段时间。 | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | 解除封禁。 | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`、`.AllowFor(...)` | 允许某个地址跳过所有阶段。 | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | 撤销允许。 | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | 将客户端的计数清零。 | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | 校验验证码答案并解除临时封禁。 | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | 删除已过期的规则和旧日志。 | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | 校验并存储设置。 | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | 通过顺序检查后，存储阶段顺序与开关状态。 | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | 将指定网段排除在边缘封禁列表之外。 | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | 执行边缘同步并记录结果。 | `EdgeSynced` |

手动封禁永远无法通过验证码解除。无论是否设置了过期时间，手动封禁都会被推送至[边缘防火墙](edge-firewalls.md)。

## 页面与翻译 {#pages-and-translations}

[中间件](middleware.md#the-pages)使用 `middleware.DefaultRender` 输出拦截页面（403，排队时为 503）和质询页面，二者均为纯英文页面。如需匹配站点的外观和语言：

- `Options.Render` 接收一个 `middleware.RenderFunc`，它会根据 `middleware.Page` 使用你自己的模板输出页面。
- `Options.FormOptions` 针对每个请求返回验证码的语言（`Locale`，例如 `zh_TW`）、页面的 CSP nonce，以及按键名提供的验证码文案（`image.label`、`pow.working`、`slider.hint` 等）；缺失的键会回退到驱动自带的英文文案。同样的语言和 nonce 也会传递给页面。
- [告警](alerts.md#wording)的文案来自 `alerts.ComposerConfig.Messages` 或 `MessagesFunc`。

## 延伸阅读 {#see-also}

- [工作原理](how-it-works.md)：各阶段的判断依据。
- [规则组件](rule-components.md)：运行时的阶段顺序。
- [扩展开发](extending.md#your-own-settings)：添加你自己的设置。
