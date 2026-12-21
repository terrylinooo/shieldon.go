# Benachrichtigungen {#alerts}

[Gesamte Dokumentation](README.md)

Das Paket `alerts` sendet Benachrichtigungen über Sperren an Slack, Discord und Telegram, und zwar über einen beliebigen `contracts.HTTPClient` (ein `*http.Client` ist einer). Es bietet Flood-Schutz und kann die Benachrichtigungen zurückhalten, bis Ihr Handler zurückgekehrt ist.

## Einrichtung {#setting-it-up}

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

Übergeben Sie `deferred` anschließend als `Options.Alerts` an die [Middleware](middleware.md). Die Benachrichtigungen einer Anfrage werden dann erst verschickt, wenn Ihr Handler zurückgekehrt ist und die Middleware die Antwort geflusht hat; der Besucher hat die Seite also bereits, bevor die Kanäle aufgerufen werden. Ohne die Middleware rufen Sie `deferred.Begin(ctx)` vor der Firewall auf und, sobald die Antwort geschrieben ist, `http.NewResponseController(w).Flush()` und danach `deferred.Send(ctx)`. net/http hält eine kleine Antwort nämlich in seinem Puffer, bis der Handler zurückkehrt; ohne den Flush wartet der Client also auf die Kanäle.

## Kanäle {#channels}

- `alerts.FromSettings` erstellt nur die Kanäle, die Sie konfiguriert haben: Bei einer leeren oder fehlenden Einstellung entfällt der zugehörige Kanal. Auch eine fehlerhafte Einstellung (eine `http://`-URL, ein Token mit Tippfehler) führt dazu, dass der Kanal entfällt; der Fehler wird an das Argument `report` gemeldet oder protokolliert, während die übrigen Kanäle und die Anfrage normal weiterlaufen. Telegram benötigt sowohl das Token als auch die Chat-ID; mit `telegram_api_base` verweisen Sie auf Ihren eigenen Bot-API-Server.
- Halten Sie die Webhook-URLs und das Bot-Token aus Ihrem Code heraus: Es handelt sich um Geheimnisse. Die Sender bewahren sie in einem `alerts.Secret` auf, das sie niemals ausgibt (`fmt` und `slog` zeigen einen Platzhalter, und JSON-, Text- und gob-Kodierung verweigern es), und die zurückgegebenen Fehler zitieren sie nie.
- Für einen anderen Dienst implementieren Sie `alerts.Sender` und übergeben ihn an `alerts.NewChannels`. Um über einen anderen HTTP-Client zu senden, implementieren Sie `alerts.WebhookPoster`.
- Um die Kanäle zu prüfen, senden Sie eine Testnachricht: Erstellen Sie sie mit `composer.Test(time.Now())`; `channels.Send(ctx, alert)` gibt dann für jeden Kanal dessen `Delivery` zurück, bei einem Fehlschlag samt Fehler.
- Discord benachrichtigt niemanden, ganz gleich, was im Text steht. Telegram bietet keinen solchen Schalter: Ein `@username` im Namen Ihrer Website benachrichtigt das betreffende Mitglied.

## Arten {#kinds}

`BanAlertsConfig.Kinds` umfasst standardmäßig nur dauerhafte Sperren (`enums.AlertKindBanEscalated`), wie in PHP. Die übrigen Arten sind `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` und `AlertKindStageBan`.

`alerts.Unthrottled` sendet zu jeder Sperre eine Benachrichtigung, sodass eine Flut von Sperren auch die Kanäle überfluten würde. Verwenden Sie es nur für Arten, bei denen keine Flut entstehen kann, etwa ausschließlich für manuelle Sperren.

## Die Drosselung {#the-throttle}

- Mit `alerts.Throttled` sendet jede Art höchstens eine Benachrichtigung pro Zeitfenster (standardmäßig 10 Minuten) und danach, zusammen mit der ersten Benachrichtigung eines späteren Zeitfensters, den Hinweis „N weitere Sperren in diesem Zeitraum“.
- Die Drosselung zählt im Zähler-Store, sodass sich alle Server, die ihn gemeinsam nutzen, auch das Limit teilen. Die Zeitfenster sind fest und richten sich nach der Uhr (10:00, 10:10, ...), nicht nach der ersten Sperre. Zwei Drosselungen auf demselben Store teilen sich ihre Zählungen: Geben Sie jeder ihren eigenen `Scope`.
- Die Zusammenfassung eines Zeitfensters wird mit der ersten Benachrichtigung eines späteren Zeitfensters verschickt. Damit sie auch dann gesendet wird, wenn keine weitere Sperre folgt, rufen Sie `send.Flush(ctx)` mindestens einmal pro Zeitfenster aus einem geplanten Job auf, und zwar so aufgebaut wie bei den Anfragen (derselbe Store, dasselbe `Window`, derselbe `Scope` und dieselben Arten). Eine Zusammenfassung wartet dafür sechs Zeitfenster lang (eine Stunde); erhöhen Sie `Lookback`, um sie länger aufzubewahren.
- Fällt der Store aus, wird keine Benachrichtigung gesendet (ein Versand ohne Zählung könnte die Kanäle überfluten); der Fehler wird gemeldet.
- Es gibt keine Wiederholungsversuche. Ein Fehler geht an `BanAlertsConfig.Report` oder an den Logger, mit Angabe des Kanals und der Antwort des Dienstes, aber niemals mit einem Geheimnis.

## Formulierung {#wording}

`alerts.ComposerConfig` nimmt den Namen und die Adresse der Website, die Zeitzone sowie `Messages` (mit den Schlüsseln wie in `alerts.DefaultMessages()`) oder eine `MessagesFunc` entgegen, die beim Erstellen einer Benachrichtigung aufgerufen wird, etwa für Übersetzungen. Die Nachrichten sind überall reiner Text: Slack erhält Blöcke mit reinem Text, bei Discord wird Markdown maskiert, Telegram erhält keine Formatierung. Für eigene Formulierungen implementieren Sie `alerts.Writer`.

## Siehe auch {#see-also}

- [Die Middleware](middleware.md#alerts-after-the-response).
- [Funktionsweise](how-it-works.md#events): die Events hinter den Benachrichtigungen.
