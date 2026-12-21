# Alerts

[All documentation](README.md)

Package `alerts` sends ban alerts to Slack, Discord and Telegram through
any `contracts.HTTPClient` (an `*http.Client` is one), with flood
protection, and can hold them until your handler has returned.

## Setting it up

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

Then pass `deferred` to the [middleware](middleware.md) as
`Options.Alerts`: the alerts of a request go out once your handler has
returned, after the middleware flushed the response, so the visitor has
the page before the channels are called. Without the middleware, call
`deferred.Begin(ctx)` before the firewall and, once the response is
written, `http.NewResponseController(w).Flush()` and then
`deferred.Send(ctx)`: net/http holds a small response in its buffer
until the handler returns, so without the flush the client waits for the
channels.

## Channels

- `alerts.FromSettings` builds only the channels you configured: an
  empty or missing setting leaves its channel out. A malformed one (an
  `http://` URL, a token with a typo) is left out too, and reported to
  its `report` argument or logged; the other channels and the request
  carry on. Telegram needs both its token and the chat id;
  `telegram_api_base` points it at your own Bot API server.
- Keep the webhook URLs and the bot token out of your code: they are
  secrets. The senders keep them in an `alerts.Secret`, which never
  prints them (`fmt` and `slog` show a placeholder, and JSON, text and
  gob encoding refuse it), and the errors they return never quote them.
- For another service, implement `alerts.Sender` and pass it to
  `alerts.NewChannels`. To post through another HTTP client, implement
  `alerts.WebhookPoster`.
- To check the channels, send a test message: write it with
  `composer.Test(time.Now())`, then `channels.Send(ctx, alert)` returns
  each channel's `Delivery`, with its error when it failed.
- Discord pings no one, whatever the text says. Telegram has no such
  switch: an `@username` in your site's name notifies that member.

## Kinds

`BanAlertsConfig.Kinds` defaults to permanent bans only
(`enums.AlertKindBanEscalated`), as in PHP. The others are
`AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`,
`AlertKindProbeBan` and `AlertKindStageBan`.

`alerts.Unthrottled` sends every ban's alert, so a flood of bans would
flood the channels. Use it only for kinds a flood cannot cause, such as
manual bans alone.

## The throttle

- With `alerts.Throttled`, a kind sends at most one alert per window (10
  minutes by default), then "N more bans during this period" with the
  first alert of a later window.
- The throttle counts in the counter store, so every server sharing it
  shares the limit. Windows are fixed and follow the clock (10:00,
  10:10, ...), not the first ban. Two throttles on one store share their
  counts: give each its own `Scope`.
- A window's summary goes out with the first alert of a later window; to
  send it even when no ban follows, call `send.Flush(ctx)` from a
  scheduled job at least once per window, built as the requests build
  it (the same store, `Window`, `Scope` and kinds). A summary waits six
  windows (an hour) for that; raise `Lookback` to keep it longer.
- When the store fails, no alert is sent (sending without the count could
  flood the channels); the failure is reported.
- Nothing is retried. A failure goes to `BanAlertsConfig.Report`, or to
  the logger, naming the channel and what the service answered, never a
  secret.

## Wording

`alerts.ComposerConfig` takes the site's name and address, the time
zone, and `Messages` (keyed as `alerts.DefaultMessages()`) or a
`MessagesFunc` called when an alert is written, for translations. The
messages are plain text everywhere: Slack gets plain text blocks,
Discord its Markdown escaped, Telegram no formatting. For a wording of
your own, implement `alerts.Writer`.

## See also

- [The middleware](middleware.md#alerts-after-the-response).
- [How it works](how-it-works.md#events): the events behind the alerts.
