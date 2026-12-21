# 工作原理 {#how-it-works}

[全部文档](README.md)

本页说明 Shieldon 如何处理请求：包括其使用的术语、防御层、每个请求都会经过的检查管道、可能得出的裁决、做出裁决的规则与过滤器，以及随之而来的封禁。

## 核心术语 {#terms}

| 术语 | 含义 |
|---|---|
| 阶段 | 检查管道中的一个步骤：一条规则或一个过滤器（`inspection.Stage`）。 |
| 规则 | 根据请求本身的特征（地址、User-Agent、请求头、路径）做出判断的阶段，位于 `inspection/checks` 包中。 |
| 过滤器 | 根据客户端一段时间内的行为（请求计数）做出判断的阶段，位于 `inspection/filters` 包中。 |
| 裁决 | 阶段做出的决定：允许、拒绝、质询或排队（`inspection.Verdict`）。 |
| 已拦截 | 获得除允许以外任何裁决的请求。 |
| 可信爬虫 | 经过 DNS 验证的搜索引擎爬虫（Google、Bing 等）。 |
| 临时封禁 | 当某个阶段（通常是过滤器）对访客发起质询时开始的封禁；会在一段时间后结束，或在访客完成验证码后解除。 |
| 永久封禁 | 不会自行结束、且验证码无法解除的封禁：包括升级封禁、未设置过期时间的手动封禁，以及未设置过期时间的阶段请求封禁。这些封禁（以及带过期时间的手动封禁）会被推送至[边缘防火墙](edge-firewalls.md)。 |
| 手动封禁 | 通过 `actions.BanIP` 创建的封禁，可设置或不设置过期时间。验证码无法解除此类封禁。 |
| 阶段请求封禁 | 某个阶段在拒绝请求时主动要求的封禁，例如蜜罐触发的封禁：默认持续一天，也可不设过期时间。 |

## 防御层 {#the-layers}

![Shieldon 的防御层：请求首先经过边缘封禁列表（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF），已封禁的客户端在此被丢弃；随后进入你的 Go 应用中的防火墙中间件与检查管道，返回 allow、deny 403、challenge 验证码或 queue 503；会过期的封禁保留在应用内，而永久封禁（由升级封禁产生，默认关闭）与手动封禁会被推送至边缘。](../../images/layers.svg)

Shieldon 运行在你的应用内部，位于各个处理器之前。可疑客户端会收到验证码并被临时封禁；持续恶意访问的客户端可能被永久封禁，而永久封禁可以推送至你的[边缘防火墙](edge-firewalls.md)，使该客户端在到达你的服务器之前就被丢弃。

## 检查管道 {#the-inspection-pipeline}

![请求在检查管道中的流转过程：各阶段按顺序执行，首先是 IP 规则与存储的规则，其次是可信爬虫、蜜罐、扫描器探测与其他规则，最后是各个过滤器；首个返回裁决的阶段决定结果；allow 放行请求进入应用，deny 返回 403，challenge 显示验证码并开始临时封禁，queue 返回 503；没有任何阶段做出裁决的请求将被放行。](../../images/pipeline.svg)

每个请求都会由 `httpx.VisitorFactory` 构建为一个 `inspection.Visitor`（包含地址、User-Agent、请求头、会话、请求方法和路径）。`shieldon.Firewall` 会将其送入 `inspection.InspectionPipeline`：即你所构建的各个阶段，按你给定的顺序执行。首个返回裁决的阶段决定结果；通过全部阶段的访客将被放行（`Verdict.Undecided()` 表示这种情况）。

以下是 PHP 版项目自带的顺序，可作为不错的起点：

| 阶段 | 构造函数 | 判断依据 |
|---|---|---|
| IP 规则 | `checks.NewIPRule` | IP 允许列表与拒绝列表（地址及 CIDR 网段）。 |
| 规则列表 | `checks.NewRuleListRule` | 规则存储中保存的允许与封禁记录。 |
| 可信爬虫 | `checks.NewTrustedBotRule` | 通过反向和正向 DNS 验证的搜索引擎。 |
| 蜜罐 | `checks.NewHoneypotRule` | 对[诱饵 URL](honeypot.md) 的请求。 |
| 扫描器探测 | `checks.NewProbeRule` | [漏洞扫描器](scanner-probes.md)尝试访问的路径。 |
| User-Agent | `checks.NewUserAgentRule` | 需要拒绝的 User-Agent 片段。 |
| 请求头 | `checks.NewHeaderRule` | 需要拒绝的请求头值，以及请求必须包含的请求头。 |
| 反向 DNS | `checks.NewRDNSRule` | 客户端的反向 DNS 名称。PHP 版默认关闭。 |
| 频率 | `filters.NewFrequencyFilter` | 每秒、每分钟、每小时和每天的请求次数。 |
| Cookie | `filters.NewCookieFilter` | 客户端是否运行了设置 Cookie 的脚本。 |
| Referer | `filters.NewRefererFilter` | 缺少 `Referer` 的请求。 |
| 每客户端会话数 | `filters.NewMultiSessionFilter` | 单个客户端持有的不同会话数。 |
| 在线访客数 | `filters.NewSessionLimitFilter` | 同时在线的访客数量。 |

请将规则放在过滤器之前：已允许的 IP 或可信爬虫在其对应规则命中后会跳过后续所有阶段。未构建的阶段不会带来任何开销。`pipeline.Judge` 会检查阶段布局，并对 PHP 版面板会提示的那些错误发出警告（例如将执行封禁的阶段放在执行允许的阶段之前）；请参阅[规则组件](rule-components.md)。

## 裁决 {#verdicts}

| 裁决 | 构造函数 | 访客从[中间件](middleware.md)收到的响应 |
|---|---|---|
| 允许（allow） | `inspection.Allow` | 进入你的处理器。 |
| 拒绝（deny） | `inspection.Deny` | 403 页面。 |
| 质询（challenge） | `inspection.Challenge` | 带有[验证码](captcha.md)的 403 页面。完成验证即可解除该访客的临时封禁、重置其计数，并跳转回其原本请求的页面。 |
| 排队（queue） | `inspection.Queue` | 503 页面，提示站点当前繁忙（达到在线人数上限）。 |

`Verdict.VisibleContext()` 是可以展示给访客的内容（`retry_after`、排队位置 `position`）；`Context()` 和 `Detail()` 可能会透露你的规则细节，仅应用于日志。判断裁决时请使用 `IsAllowed()`，而不是与你自己构造的值进行比较：没有任何阶段做出裁决的请求，其结果是一个原因为空的允许裁决。

## 规则 {#rules}

- **IP 规则**：支持 IPv4、IPv6 地址及 CIDR 网段。允许列表优先；`denyAll` 会拒绝所有未被允许的地址。
- **规则列表**：读取规则存储中的允许与封禁记录（包括手动允许与封禁、临时封禁，以及各阶段请求的封禁）。
- **可信爬虫**：通过反向和正向 DNS 验证 Google、Bing、Yahoo、Yandex、Facebook 和 Twitter（`checks.DefaultTrustedBots()`）以及你自行添加的爬虫。可信爬虫会被放行；冒用其 User-Agent 的伪造者会被拒绝。每个地址的验证结果都会被记住，新地址则在单客户端及全局的查询预算内进行验证，从而防止大量伪造爬虫的洪水请求让所有请求都卡在 DNS 查询上。请为其提供一个包装 `dns.SystemResolver` 的 `dns.CachedResolver`。
- **蜜罐**：封禁请求诱饵 URL 的客户端；请参阅[蜜罐](honeypot.md)。
- **扫描器探测**：拒绝扫描器常试探的路径（如 `/.env` 或 `/wp-login.php`），并封禁持续试探的客户端；请参阅[扫描器探测](scanner-probes.md)。
- **User-Agent**：拒绝匹配的 User-Agent 片段（例如 SEO 爬虫和网页归档工具），并可选择拒绝空 User-Agent。
- **请求头**：拒绝指定的请求头值，并要求请求必须包含所有浏览器都会发送的请求头。
- **反向 DNS**：拒绝位于所列域名下的主机名，并可选择拒绝没有主机名或主机名无法反向解析回原地址的客户端。它会对每个新地址执行 DNS 查询且没有查询预算限制，因此仅应在有其他机制限制查询量的前提下使用，例如 CDN 或代理的速率限制。

## 过滤器 {#filters}

过滤器统计每个客户端的行为，并对超出限制的客户端发起质询：

- **频率**：每秒、每分钟、每小时和每天的请求次数。每项限制都是 `filters.FrequencyConfig` 中的一个 `*int`；设为 nil 即关闭该限制，而 `DefaultFrequencyConfig()` 不设置任何限制，因此请自行设置所需的各项。PHP 版项目的默认值分别为 5、60、1,000 和 5,000。
- **Cookie**：检查由 JavaScript 设置的 Cookie。请在页面的 `<head>` 中输出 `CookieFilter.Script(nonce)`；从未运行该脚本的客户端会被质询。请参阅 [JavaScript Cookie](javascript-cookie.md)。
- **Referer**：拦截没有 `Referer` 的请求。
- **每客户端会话数**：限制单个客户端拥有的不同会话数（对应中间件的 `SessionID` 选项）。
- **在线访客数**：限制同时在线的访客数。超出上限的访客不会被质询，而是进入排队（返回 503）。由于访客按会话计数，丢弃会话 Cookie 的机器人每次请求都会占用一个新名额：因此请将频率过滤器放在它前面。

客户端按 IPv4 地址或 IPv6 网段（默认为 `/64`，可通过各过滤器配置中的 `IPv6Prefix` 设置）进行识别。计数保存在计数器存储中，所有服务器必须共享该存储（参阅[存储](storage.md)）。

## 封禁 {#bans}

- **临时封禁**（`rules.NewTemporaryBans`，通过 `shieldon.WithTemporaryBans` 传入）：被某个阶段质询的访客会被封禁你所设定的秒数（PHP 版默认为一小时），在此期间每次请求都会看到验证码，直到完成验证或封禁结束。若不使用临时封禁，质询仅在触发限制的统计窗口内有效。
- **升级封禁**（与 PHP 版一样默认关闭）：将 `rules.DefaultEscalation()`（或 `rules.NewEscalation`）传给 `checks.NewRuleListRule` 即可开启：已被封禁的访客若仍接连快速发送请求（连续 10 次请求，每次与上一次间隔不超过 5 秒；停顿 1,800 秒则重新计数），将被永久封禁。已封禁访客的每次请求都会带来一次写入。请谨慎开启：正常用户也可能误触（例如有人反复刷新质询页面、单页应用每个视图会并发多个请求，或大量用户共用同一地址）。
- **手动封禁**通过 `actions.BanIP` 创建；验证码无法解除。`actions.UnbanIP` 可解除封禁，`actions.AllowIP` 可允许某个地址。
- **阶段请求的封禁**：[蜜罐](honeypot.md)和[扫描器探测](scanner-probes.md)会自行封禁客户端；你自己的阶段同样可以做到，只需返回 `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))`（或 `inspection.BanForGood()`）。这些封禁由你通过 `shieldon.WithRequestedBans` 传入的 `rules.RequestedBans` 存储。

所有封禁都由规则列表阶段读取。若没有该阶段，临时封禁仍会被存储，但不会产生任何效果。永久封禁可以推送至[边缘防火墙](edge-firewalls.md)。

## 事件 {#events}

防火墙及各项运行时操作会分发事件（位于 `events` 包）：`VisitorBlocked`、`IPBanned`、`BanEscalated`、`CaptchaPassed`、`IPUnbanned`、`IPAllowed`、`AllowRevoked`、`CountersReset`、`ExpiredPruned`、`SettingsUpdated` 和 `EdgeSynced`。通过 `shieldon.WithEvents` 传入一个 `dispatch.EventDispatcher`，并使用 `dispatch.On` 进行监听：

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

如需像 PHP 版面板那样记录被拦截的请求，可在这样的监听器中通过 `logs.Repository`（SQL 实现为 `sqlstore.NewLogRepository`）写入日志。

## 延伸阅读 {#see-also}

- [中间件](middleware.md)与[框架](frameworks.md)。
- [配置](configuration.md)：运行时设置与运行时操作。
