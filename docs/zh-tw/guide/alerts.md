# 警報 {#alerts}

[所有文件](README.md)

套件 `alerts` 可透過任何 `contracts.HTTPClient`（`*http.Client` 即是其中一種）將封鎖警報傳送至 Slack、Discord 與 Telegram，內建防洗版機制，並可將警報暫緩到您的 handler（處理器）回傳之後再送出。

## 設定方式 {#setting-it-up}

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

接著將 `deferred` 作為 `Options.Alerts` 傳給[中介軟體](middleware.md)：請求產生的警報會在您的 handler 回傳、且中介軟體已將回應送出（flush）之後才發送，因此訪客會先收到頁面，之後才會呼叫各通知管道。若未使用中介軟體，請在防火牆之前呼叫 `deferred.Begin(ctx)`，並在回應寫入後依序呼叫 `http.NewResponseController(w).Flush()` 與 `deferred.Send(ctx)`：net/http 會將較小的回應保留在緩衝區中，直到 handler 回傳為止，因此若沒有先 flush，用戶端就得等待各通知管道傳送完畢。

## 通知管道 {#channels}

- `alerts.FromSettings` 只會建立您有設定的管道：設定為空或缺少時，該管道就會略過。格式錯誤的設定（例如 `http://` 開頭的 URL、打錯字的 token）同樣會被略過，並回報給其 `report` 引數或寫入日誌；其他管道與該請求則照常進行。Telegram 需要同時設定 token 與 chat id；`telegram_api_base` 可將它指向您自己的 Bot API 伺服器。
- 請勿將 webhook URL 與 bot token 寫在程式碼中：它們屬於機密資訊。傳送器會將其保存在 `alerts.Secret` 中，該型別絕不會輸出其內容（`fmt` 與 `slog` 只會顯示預留文字，而 JSON、文字與 gob 編碼則會拒絕處理），傳送器回傳的錯誤也絕不會引用這些值。
- 若要串接其他服務，請實作 `alerts.Sender` 並傳給 `alerts.NewChannels`。若要透過其他 HTTP 用戶端發送，請實作 `alerts.WebhookPoster`。
- 若要檢查各管道是否正常，可傳送一則測試訊息：先以 `composer.Test(time.Now())` 產生訊息，接著 `channels.Send(ctx, alert)` 會回傳每個管道的 `Delivery`，傳送失敗時並附上錯誤。
- 無論內文寫了什麼，Discord 都不會提及（ping）任何人。Telegram 則沒有這樣的開關：若網站名稱中含有 `@username`，就會通知該成員。

## 警報類型 {#kinds}

`BanAlertsConfig.Kinds` 預設只包含永久封鎖（`enums.AlertKindBanEscalated`），與 PHP 專案相同。其他類型有 `AlertKindTemporaryBan`、`AlertKindManualBan`、`AlertKindHoneypotBan`、`AlertKindProbeBan` 與 `AlertKindStageBan`。

`alerts.Unthrottled` 會為每一筆封鎖都發送警報，因此大量封鎖也會讓通知管道跟著洗版。請只將它用於不會因大量攻擊而觸發的類型，例如僅限手動封鎖。

## 防洗版機制 {#the-throttle}

- 使用 `alerts.Throttled` 時，每種類型在每個時間窗內最多只發送一則警報（預設為 10 分鐘），其餘則會在之後某個時間窗的第一則警報中，以「此期間另有 N 筆封鎖」一併告知。
- 防洗版機制在計數器儲存區中計數，因此共用該儲存區的所有伺服器也會共用此上限。時間窗是固定的，並依時鐘劃分（10:00、10:10……），而非從第一筆封鎖起算。同一個儲存區上的兩個防洗版機制會共用計數：請為它們各自設定專屬的 `Scope`。
- 某個時間窗的摘要會隨著之後時間窗的第一則警報送出；若要在沒有後續封鎖時也能送出摘要，請在排程工作中至少每個時間窗呼叫一次 `send.Flush(ctx)`，且其建構方式須與處理請求時相同（相同的儲存區、`Window`、`Scope` 與類型）。摘要為此最多會等待六個時間窗（一小時）；調高 `Lookback` 即可保留更久。
- 儲存區發生故障時不會發送任何警報（在無法計數的情況下發送可能會讓通知管道洗版）；該故障會被回報。
- 不會進行任何重試。失敗會交給 `BanAlertsConfig.Report` 處理，或寫入 logger，內容會指出是哪個管道以及該服務的回應，但絕不包含任何機密。

## 訊息文字 {#wording}

`alerts.ComposerConfig` 可設定網站名稱與網址、時區，以及 `Messages`（鍵值與 `alerts.DefaultMessages()` 相同），或改用在撰寫警報時呼叫的 `MessagesFunc` 來提供翻譯。訊息在各處皆為純文字：Slack 收到的是純文字區塊，Discord 的 Markdown 會被跳脫，Telegram 則不套用任何格式。若要使用自訂的訊息文字，請實作 `alerts.Writer`。

## 延伸閱讀 {#see-also}

- [中介軟體](middleware.md#alerts-after-the-response)。
- [運作原理](how-it-works.md#events)：警報背後的事件。
