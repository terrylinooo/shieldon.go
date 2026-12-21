# 告警 {#alerts}

[全部文档](README.md)

`alerts` 包可通过任意 `contracts.HTTPClient`（`*http.Client` 即是其一）向 Slack、Discord 和 Telegram 发送封禁告警，内置防洪泛机制，并可将告警暂缓到你的处理器返回之后再发送。

## 配置方法 {#setting-it-up}

```go
clk := clock.System{}
var ruleStore rules.RuleRepository // your rule store
var counters *sqlstore.CounterStore // your counter store
var pipeline *inspection.InspectionPipeline

// nil: an http.Client with a short timeout that follows no redirects.
poster := alerts.NewHTTPWebhookPoster(nil)
// Only the channels you configured; a malformed one is logged and left out.
channels := alerts.FromSettings(poster, map[string]string{
	"slack_webhook_url":   os.Getenv("SHIELDON_SLACK_WEBHOOK_URL"),
	"discord_webhook_url": os.Getenv("SHIELDON_DISCORD_WEBHOOK_URL"),
	"telegram_bot_token":  os.Getenv("SHIELDON_TELEGRAM_BOT_TOKEN"),
	"telegram_chat_id":    os.Getenv("SHIELDON_TELEGRAM_CHAT_ID"),
}, nil, nil)

throttleConfig := alerts.DefaultThrottleConfig() // one alert per kind every 10 minutes
throttle, err := alerts.NewThrottle(counters, clk, throttleConfig)
if err != nil {
	log.Fatal(err)
}
composer, err := alerts.NewComposer(alerts.ComposerConfig{Site: "example.com", TimeZone: "Asia/Taipei"})
if err != nil {
	log.Fatal(err)
}
send, err := alerts.Throttled(channels, throttle, alerts.BanAlertsConfig{
	Writer: composer,
	Kinds:  []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindManualBan},
})
if err != nil {
	log.Fatal(err)
}
deferred := alerts.NewDeferredAlerts(send)

// The alerts' listeners and your own, such as a log of blocked visitors.
logBlocked := dispatch.On(func(_ context.Context, e *events.VisitorBlocked) error {
	slog.Info("shieldon blocked a visitor", "ip", e.Visitor.IP())
	return nil
})
dispatcher := dispatch.New(append(deferred.Listeners(), logBlocked)...)

bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatcher), shieldon.WithTemporaryBans(bans))
ban := actions.NewBanIP(ruleStore, clk, dispatcher) // manual bans alert too
_, _ = firewall, ban
// Pass deferred as middleware.Options.Alerts; from a scheduled job,
// send.Flush(ctx) sends the summaries no later ban brings.
```

然后将 `deferred` 作为 `Options.Alerts` 传给[中间件](middleware.md)：这样，一个请求产生的告警会在你的处理器返回、且中间件刷新响应之后才发出，访客在各渠道被调用之前就已拿到页面。如果不使用该中间件，请在防火墙之前调用 `deferred.Begin(ctx)`，并在响应写入后依次调用 `http.NewResponseController(w).Flush()` 和 `deferred.Send(ctx)`：net/http 会把较小的响应留在缓冲区中，直到处理器返回，因此如果不刷新，客户端就要等待各渠道发送完毕。

## 渠道 {#channels}

- `alerts.FromSettings` 只会创建你已配置的渠道：设置项为空或缺失时，对应渠道不会被创建。格式有误的设置项（例如 `http://` URL，或含有拼写错误的 token）同样会被跳过，并报告给其 `report` 参数或写入日志；其他渠道以及请求本身照常进行。Telegram 需要同时提供 token 和 chat id；`telegram_api_base` 可将其指向你自己的 Bot API 服务器。
- 请勿将 Webhook URL 和 Bot token 写在代码中：它们属于机密信息。发送器会将其保存在 `alerts.Secret` 中，该类型绝不会输出其内容（`fmt` 和 `slog` 只显示占位符，JSON、文本和 gob 编码会直接拒绝），发送器返回的错误中也绝不会引用这些信息。
- 如需接入其他服务，请实现 `alerts.Sender` 并将其传给 `alerts.NewChannels`。如需通过其他 HTTP 客户端发送，请实现 `alerts.WebhookPoster`。
- 如需检查各渠道是否可用，可以发送一条测试消息：先用 `composer.Test(time.Now())` 生成消息，然后 `channels.Send(ctx, alert)` 会返回每个渠道的 `Delivery`，发送失败时附带相应错误。
- 无论消息内容如何，Discord 都不会提醒任何人。Telegram 没有这样的开关：如果站点名称中含有 `@username`，就会通知该成员。

## 告警类型 {#kinds}

`BanAlertsConfig.Kinds` 默认仅包含永久封禁（`enums.AlertKindBanEscalated`），与 PHP 版一致。其他类型包括 `AlertKindTemporaryBan`、`AlertKindManualBan`、`AlertKindHoneypotBan`、`AlertKindProbeBan` 和 `AlertKindStageBan`。

`alerts.Unthrottled` 会为每一次封禁都发送告警，因此大量封禁会导致告警刷屏。请仅将其用于不会因洪泛而大量产生的类型，例如仅针对手动封禁。

## 限流 {#the-throttle}

- 使用 `alerts.Throttled` 时，每种类型在每个时间窗口内（默认 10 分钟）最多发送一条告警，随后在之后某个窗口的第一条告警中附带“本时段内另有 N 次封禁”。
- 限流计数保存在计数器存储中，因此共享该存储的所有服务器也共享同一限额。时间窗口是固定的，按时钟对齐（10:00、10:10……），而非从首次封禁开始计时。同一存储上的两个限流器会共享计数：请为每个限流器指定各自的 `Scope`。
- 某个窗口的汇总会随之后某个窗口的第一条告警一同发出；若希望在之后没有新封禁时也发送汇总，请通过定时任务至少每个窗口调用一次 `send.Flush(ctx)`，其构建方式须与请求中的构建方式一致（相同的存储、`Window`、`Scope` 和告警类型）。汇总为此最多等待六个窗口（一小时）；如需保留更久，请调大 `Lookback`。
- 存储出错时不会发送任何告警（在无法计数的情况下发送可能导致告警刷屏）；该故障会被报告。
- 失败不会重试。失败信息会发送到 `BanAlertsConfig.Report` 或写入日志，其中会注明渠道名称及服务端的响应内容，但绝不包含机密信息。

## 消息文案 {#wording}

`alerts.ComposerConfig` 接收站点名称与地址、时区，以及 `Messages`（键名与 `alerts.DefaultMessages()` 相同）或在生成告警时调用的 `MessagesFunc`（用于翻译）。所有渠道的消息均为纯文本：Slack 收到纯文本块，Discord 中的 Markdown 会被转义，Telegram 不使用任何格式。如需自定义文案，请实现 `alerts.Writer`。

## 延伸阅读 {#see-also}

- [中间件](middleware.md#alerts-after-the-response)。
- [工作原理](how-it-works.md#events)：告警背后的事件。
