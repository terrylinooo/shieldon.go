# アラート {#alerts}

[すべてのドキュメント](README.md)

パッケージ `alerts` は、任意の `contracts.HTTPClient`（`*http.Client` もその一つです）を通じて BAN のアラートを Slack、Discord、Telegram に送信します。フラッド保護を備えており、ハンドラーが処理を終えるまで送信を保留することもできます。

## 設定方法 {#setting-it-up}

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

次に、`deferred` を `Options.Alerts` として[ミドルウェア](middleware.md)に渡します。こうすると、リクエストのアラートはハンドラーが処理を終え、ミドルウェアがレスポンスをフラッシュした後に送信されるため、各チャンネルへの通知より先に訪問者へページが届きます。ミドルウェアを使わない場合は、ファイアウォールの前で `deferred.Begin(ctx)` を呼び出し、レスポンスを書き込んだ後で `http.NewResponseController(w).Flush()`、続けて `deferred.Send(ctx)` を呼び出してください。net/http は小さなレスポンスをハンドラーが処理を終えるまでバッファーに保持するため、フラッシュしないとクライアントはチャンネルへの送信が終わるまで待たされます。

## チャンネル {#channels}

- `alerts.FromSettings` は、設定したチャンネルだけを作成します。設定が空または未指定のチャンネルは含まれません。形式が不正な設定（`http://` の URL や、打ち間違いのあるトークンなど）も除外され、引数 `report` に報告されるか、ログに記録されます。その場合も他のチャンネルとリクエストの処理はそのまま続行されます。Telegram にはトークンとチャット ID の両方が必要です。`telegram_api_base` を指定すると、独自の Bot API サーバーを利用できます。
- Webhook の URL とボットのトークンは機密情報なので、コードに直接書かないでください。送信側はこれらを `alerts.Secret` に保持し、決して出力しません（`fmt` や `slog` ではプレースホルダーが表示され、JSON、テキスト、gob へのエンコードは拒否されます）。また、送信側が返すエラーにもこれらの値は含まれません。
- 他のサービスに送信するには、`alerts.Sender` を実装して `alerts.NewChannels` に渡します。別の HTTP クライアントを使って送信するには、`alerts.WebhookPoster` を実装します。
- チャンネルの動作を確認するには、テストメッセージを送信します。`composer.Test(time.Now())` でメッセージを作成すると、`channels.Send(ctx, alert)` が各チャンネルの `Delivery` を返し、失敗した場合はそのエラーも含まれます。
- Discord では、本文の内容にかかわらず誰にもメンション通知は送られません。Telegram にはそのような設定がないため、サイト名に `@username` が含まれていると、そのメンバーに通知が届きます。

## 種類 {#kinds}

`BanAlertsConfig.Kinds` のデフォルトは、PHP 版と同じく永久 BAN（`enums.AlertKindBanEscalated`）のみです。その他の種類は `AlertKindTemporaryBan`、`AlertKindManualBan`、`AlertKindHoneypotBan`、`AlertKindProbeBan`、`AlertKindStageBan` です。

`alerts.Unthrottled` はすべての BAN のアラートを送信するため、BAN が大量に発生するとチャンネルもアラートであふれてしまいます。手動 BAN のみなど、大量発生しようのない種類に限って使用してください。

## スロットル {#the-throttle}

- `alerts.Throttled` を使うと、各種類のアラートは 1 ウィンドウ（デフォルトは 10 分）あたり最大 1 件しか送信されません。それ以降の BAN は、次のウィンドウの最初のアラートとともに「この期間中にさらに N 件の BAN」として通知されます。
- スロットルはカウンターストアで集計されるため、ストアを共有するすべてのサーバーで上限も共有されます。ウィンドウは固定で、最初の BAN ではなく時計に沿って区切られます（10:00、10:10、…）。1 つのストアに 2 つのスロットルを置くと集計も共有されるため、それぞれに専用の `Scope` を指定してください。
- ウィンドウの集計は、次のウィンドウの最初のアラートとともに送信されます。後続の BAN がなくても送信したい場合は、定期実行ジョブから少なくとも 1 ウィンドウに 1 回 `send.Flush(ctx)` を呼び出してください。その際は、リクエスト側と同じ構成（同じストア、`Window`、`Scope`、種類）で作成する必要があります。集計はこの呼び出しを 6 ウィンドウ分（1 時間）待ちます。より長く保持するには `Lookback` を増やしてください。
- ストアで障害が発生した場合、アラートは送信されません（件数を確認せずに送信するとチャンネルがあふれるおそれがあるためです）。障害は報告されます。
- 再試行は一切行われません。失敗は `BanAlertsConfig.Report`、またはロガーに送られ、チャンネル名とサービスからの応答内容が示されます。機密情報が含まれることはありません。

## 文面 {#wording}

`alerts.ComposerConfig` には、サイト名とアドレス、タイムゾーン、そして `Messages`（キーは `alerts.DefaultMessages()` と同じ）を指定します。翻訳を行う場合は、代わりにアラート作成時に呼び出される `MessagesFunc` を指定できます。メッセージはどのチャンネルでもプレーンテキストです。Slack にはプレーンテキストのブロック、Discord には Markdown をエスケープしたテキスト、Telegram には書式なしのテキストが送られます。独自の文面を使うには、`alerts.Writer` を実装してください。

## 関連項目 {#see-also}

- [ミドルウェア](middleware.md#alerts-after-the-response)。
- [仕組み](how-it-works.md#events)：アラートの元になるイベント。
