# Уведомления {#alerts}

[Вся документация](README.md)

Пакет `alerts` отправляет уведомления о блокировках в Slack, Discord и Telegram через любой `contracts.HTTPClient` (например, `*http.Client`), с защитой от флуда, и может откладывать их отправку до завершения работы вашего обработчика.

## Настройка {#setting-it-up}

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

Затем передайте `deferred` в [middleware](middleware.md) как `Options.Alerts`. Тогда уведомления запроса отправляются после возврата из вашего обработчика, когда middleware уже сбросило ответ, поэтому посетитель получает страницу до обращения к каналам. Без middleware вызовите `deferred.Begin(ctx)` перед файрволом, а после записи ответа вызовите `http.NewResponseController(w).Flush()` и затем `deferred.Send(ctx)`. net/http держит небольшой ответ в буфере до возврата из обработчика, поэтому без сброса клиент будет ждать, пока отработают каналы.

## Каналы {#channels}

- `alerts.FromSettings` создаёт только настроенные вами каналы: если параметр пуст или отсутствует, канал не создаётся. Некорректный параметр (URL с `http://`, токен с опечаткой) тоже пропускается, а ошибка передаётся в аргумент `report` или записывается в журнал. Остальные каналы и обработка запроса продолжают работать. Для Telegram нужны и токен, и chat id. Параметр `telegram_api_base` направляет запросы на ваш собственный сервер Bot API.
- Не храните URL вебхуков и токен бота в коде, потому что это секреты. Отправители хранят их в `alerts.Secret`, который никогда их не выводит: `fmt` и `slog` показывают заглушку, а кодирование в JSON, текст и gob завершается отказом. Возвращаемые ошибки тоже никогда их не содержат.
- Чтобы подключить другой сервис, реализуйте `alerts.Sender` и передайте его в `alerts.NewChannels`. Чтобы отправлять уведомления через другой HTTP-клиент, реализуйте `alerts.WebhookPoster`.
- Чтобы проверить каналы, отправьте тестовое сообщение. Составьте его с помощью `composer.Test(time.Now())`, после чего `channels.Send(ctx, alert)` вернёт `Delivery` для каждого канала, а при сбое и его ошибку.
- Discord никого не упоминает, что бы ни было написано в тексте. В Telegram такого переключателя нет: `@username` в названии вашего сайта отправит оповещение этому участнику.

## Типы {#kinds}

По умолчанию `BanAlertsConfig.Kinds` включает только постоянные блокировки (`enums.AlertKindBanEscalated`), как и в PHP. Другие типы: `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` и `AlertKindStageBan`.

`alerts.Unthrottled` отправляет уведомление о каждой блокировке, поэтому поток блокировок обернётся потоком сообщений в каналах. Используйте его только для типов, которые не могут возникнуть лавинообразно, например только для ручных блокировок.

## Ограничение частоты {#the-throttle}

- С `alerts.Throttled` для каждого типа отправляется не более одного уведомления за окно (по умолчанию 10 минут). Затем вместе с первым уведомлением одного из следующих окон приходит сообщение «ещё N блокировок за этот период».
- Ограничение ведёт подсчёт в хранилище счётчиков, поэтому все серверы, использующие общее хранилище, делят и общий лимит. Окна фиксированные и привязаны к часам (10:00, 10:10, ...), а не к первой блокировке. Два ограничителя на одном хранилище делят счётчики, поэтому задайте каждому собственный `Scope`.
- Сводка окна отправляется вместе с первым уведомлением одного из следующих окон. Чтобы она уходила, даже если новых блокировок нет, вызывайте `send.Flush(ctx)` из задачи по расписанию не реже раза за окно. Ограничитель в этой задаче нужно собрать так же, как при обработке запросов: с тем же хранилищем, `Window`, `Scope` и типами. Сводка ждёт этого шесть окон (один час). Чтобы хранить её дольше, увеличьте `Lookback`.
- При сбое хранилища уведомление не отправляется: отправка без подсчёта могла бы завалить каналы сообщениями. Сам сбой при этом сообщается.
- Повторных попыток нет. Сбой передаётся в `BanAlertsConfig.Report` или в журнал с указанием канала и ответа сервиса, но без секретов.

## Текст уведомлений {#wording}

`alerts.ComposerConfig` принимает название и адрес сайта, часовой пояс и `Messages` (с ключами как в `alerts.DefaultMessages()`). Для переводов вместо них можно передать `MessagesFunc`, которая вызывается при составлении уведомления. Сообщения везде передаются простым текстом: в Slack это блоки простого текста, в Discord разметка Markdown экранируется, в Telegram форматирование не используется. Чтобы задать собственный текст, реализуйте `alerts.Writer`.

## См. также {#see-also}

- [Middleware](middleware.md#alerts-after-the-response).
- [Как это работает](how-it-works.md#events): события, на основе которых формируются уведомления.
