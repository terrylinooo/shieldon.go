# 알림 {#alerts}

[전체 문서](README.md)

`alerts` 패키지는 모든 `contracts.HTTPClient`(`*http.Client`도 그중 하나입니다)를 통해 Slack, Discord, Telegram으로 차단 알림을 보냅니다. 폭주 방지 기능을 갖추고 있으며, 핸들러가 반환될 때까지 알림을 보류할 수도 있습니다.

## 설정하기 {#setting-it-up}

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

그런 다음 `deferred`를 [미들웨어](middleware.md)에 `Options.Alerts`로 전달합니다. 그러면 요청의 알림은 핸들러가 반환되고 미들웨어가 응답을 플러시한 뒤에 전송되므로, 방문자는 채널을 호출하기 전에 페이지를 받습니다. 미들웨어 없이 사용할 때는 방화벽보다 먼저 `deferred.Begin(ctx)`를 호출하고, 응답을 작성한 뒤 `http.NewResponseController(w).Flush()`와 `deferred.Send(ctx)`를 차례로 호출하세요. net/http는 크기가 작은 응답을 핸들러가 반환될 때까지 버퍼에 보관하므로, 플러시하지 않으면 클라이언트가 채널 호출이 끝날 때까지 기다리게 됩니다.

## 채널 {#channels}

- `alerts.FromSettings`는 구성한 채널만 만듭니다. 설정이 비어 있거나 없으면 해당 채널은 제외됩니다. 형식이 잘못된 설정(`http://` URL, 오타가 있는 토큰 등)도 제외되며, 이 사실은 `report` 인수로 보고되거나 로그에 기록됩니다. 나머지 채널과 요청은 그대로 진행됩니다. Telegram에는 토큰과 채팅 ID가 모두 필요하며, `telegram_api_base`로 자체 Bot API 서버를 지정할 수 있습니다.
- 웹훅 URL과 봇 토큰은 비밀 정보이므로 코드에 넣지 마세요. 발신자는 이를 `alerts.Secret`에 보관하며, 이 값은 절대 출력되지 않습니다(`fmt`와 `slog`는 자리 표시자를 표시하고, JSON, 텍스트, gob 인코딩은 이를 거부합니다). 발신자가 반환하는 오류에도 이 값은 절대 포함되지 않습니다.
- 다른 서비스를 사용하려면 `alerts.Sender`를 구현하여 `alerts.NewChannels`에 전달하세요. 다른 HTTP 클라이언트로 게시하려면 `alerts.WebhookPoster`를 구현하세요.
- 채널을 확인하려면 테스트 메시지를 보내세요. `composer.Test(time.Now())`로 메시지를 작성하면 `channels.Send(ctx, alert)`가 채널별 `Delivery`를 반환하며, 실패한 경우 오류도 함께 담깁니다.
- Discord는 텍스트 내용과 관계없이 아무도 멘션하지 않습니다. Telegram에는 이런 설정이 없으므로, 사이트 이름에 `@username`이 들어 있으면 해당 멤버에게 알림이 갑니다.

## 종류 {#kinds}

`BanAlertsConfig.Kinds`의 기본값은 PHP와 마찬가지로 영구 차단(`enums.AlertKindBanEscalated`)뿐입니다. 그 밖의 종류로는 `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan`, `AlertKindStageBan`이 있습니다.

`alerts.Unthrottled`는 모든 차단의 알림을 보내므로, 차단이 폭주하면 채널에도 알림이 폭주합니다. 수동 차단만 다루는 경우처럼 폭주가 일어날 수 없는 종류에만 사용하세요.

## 빈도 제한 {#the-throttle}

- `alerts.Throttled`를 사용하면 각 종류는 윈도우(기본값 10분)마다 최대 한 번만 알림을 보내며, 이후 윈도우의 첫 알림과 함께 "이 기간 동안 N건의 차단이 더 있었습니다"를 보냅니다.
- 빈도 제한은 카운터 저장소에서 집계되므로, 이 저장소를 공유하는 모든 서버가 같은 제한을 공유합니다. 윈도우는 첫 차단이 아니라 시각에 맞춰 고정됩니다(10:00, 10:10, ...). 하나의 저장소에 빈도 제한 두 개를 두면 카운트를 공유하므로, 각각에 고유한 `Scope`를 지정하세요.
- 윈도우의 요약은 이후 윈도우의 첫 알림과 함께 전송됩니다. 뒤따르는 차단이 없어도 요약을 보내려면, 예약된 작업에서 윈도우마다 최소 한 번 `send.Flush(ctx)`를 호출하세요. 이때 요청에서와 같은 방식(같은 저장소, `Window`, `Scope`, 종류)으로 구성해야 합니다. 요약은 이를 위해 윈도우 6개(1시간) 동안 대기하며, 더 오래 유지하려면 `Lookback`을 늘리세요.
- 저장소에 장애가 나면 알림을 보내지 않으며(카운트 없이 보내면 채널에 알림이 폭주할 수 있기 때문입니다), 장애는 보고됩니다.
- 재시도는 하지 않습니다. 실패는 `BanAlertsConfig.Report` 또는 로거로 전달되며, 채널과 서비스의 응답 내용을 담되 비밀 정보는 절대 담지 않습니다.

## 문구 {#wording}

`alerts.ComposerConfig`는 사이트 이름과 주소, 시간대, 그리고 번역을 위한 `Messages`(`alerts.DefaultMessages()`와 같은 키 사용) 또는 알림을 작성할 때 호출되는 `MessagesFunc`를 받습니다. 메시지는 어디서나 일반 텍스트입니다. Slack에는 일반 텍스트 블록으로, Discord에는 Markdown을 이스케이프하여, Telegram에는 서식 없이 전송됩니다. 문구를 직접 정하려면 `alerts.Writer`를 구현하세요.

## 참고 {#see-also}

- [미들웨어](middleware.md#alerts-after-the-response).
- [작동 방식](how-it-works.md#events): 알림의 바탕이 되는 이벤트.
