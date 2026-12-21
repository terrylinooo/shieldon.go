# Alertas {#alerts}

[Toda la documentación](README.md)

El paquete `alerts` envía alertas de bloqueos a Slack, Discord y Telegram a través de cualquier `contracts.HTTPClient` (un `*http.Client` lo es), con protección contra inundaciones, y puede retenerlas hasta que tu handler haya terminado.

## Configuración {#setting-it-up}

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

Después, pasa `deferred` al [middleware](middleware.md) como `Options.Alerts`: las alertas de una petición se envían cuando tu handler ha terminado, después de que el middleware haya vaciado la respuesta, de modo que el visitante ya tiene la página antes de que se llame a los canales. Sin el middleware, llama a `deferred.Begin(ctx)` antes del firewall y, una vez escrita la respuesta, a `http.NewResponseController(w).Flush()` y luego a `deferred.Send(ctx)`: net/http retiene una respuesta pequeña en su búfer hasta que el handler termina, así que sin el vaciado el cliente espera a los canales.

## Canales {#channels}

- `alerts.FromSettings` construye solo los canales que hayas configurado: un ajuste vacío o ausente deja fuera su canal. Uno mal formado (una URL `http://`, un token con una errata) también se deja fuera, y se notifica a su argumento `report` o se registra en el log; los demás canales y la petición siguen adelante. Telegram necesita tanto su token como el id del chat; `telegram_api_base` lo dirige a tu propio servidor de Bot API.
- Mantén las URL de los webhooks y el token del bot fuera de tu código: son secretos. Los emisores los guardan en un `alerts.Secret`, que nunca los muestra (`fmt` y `slog` muestran un marcador, y la codificación JSON, de texto y gob lo rechaza), y los errores que devuelven nunca los citan.
- Para otro servicio, implementa `alerts.Sender` y pásalo a `alerts.NewChannels`. Para publicar a través de otro cliente HTTP, implementa `alerts.WebhookPoster`.
- Para comprobar los canales, envía un mensaje de prueba: redáctalo con `composer.Test(time.Now())` y, después, `channels.Send(ctx, alert)` devuelve el `Delivery` de cada canal, con su error si falló.
- Discord no menciona a nadie, diga lo que diga el texto. Telegram no tiene ese interruptor: un `@username` en el nombre de tu sitio notifica a ese miembro.

## Tipos {#kinds}

`BanAlertsConfig.Kinds` incluye por defecto solo los bloqueos permanentes (`enums.AlertKindBanEscalated`), como en PHP. Los demás son `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` y `AlertKindStageBan`.

`alerts.Unthrottled` envía la alerta de cada bloqueo, por lo que una avalancha de bloqueos inundaría los canales. Úsalo solo para tipos que una avalancha no pueda provocar, como únicamente los bloqueos manuales.

## La limitación de envíos {#the-throttle}

- Con `alerts.Throttled`, cada tipo envía como máximo una alerta por ventana (10 minutos por defecto) y, después, «N bloqueos más durante este periodo» junto con la primera alerta de una ventana posterior.
- La limitación cuenta en el almacén de contadores, así que todos los servidores que lo comparten comparten el límite. Las ventanas son fijas y siguen el reloj (10:00, 10:10, ...), no el primer bloqueo. Dos limitaciones sobre un mismo almacén comparten sus cuentas: da a cada una su propio `Scope`.
- El resumen de una ventana se envía con la primera alerta de una ventana posterior; para enviarlo aunque no llegue ningún bloqueo, llama a `send.Flush(ctx)` desde una tarea programada al menos una vez por ventana, construida igual que la construyen las peticiones (el mismo almacén, `Window`, `Scope` y tipos). Un resumen espera seis ventanas (una hora) para ello; aumenta `Lookback` para conservarlo más tiempo.
- Cuando el almacén falla, no se envía ninguna alerta (enviar sin la cuenta podría inundar los canales); el fallo se notifica.
- No se reintenta nada. Un fallo va a `BanAlertsConfig.Report`, o al logger, indicando el canal y lo que respondió el servicio, nunca un secreto.

## Redacción {#wording}

`alerts.ComposerConfig` recibe el nombre y la dirección del sitio, la zona horaria y `Messages` (con las claves de `alerts.DefaultMessages()`) o una `MessagesFunc` a la que se llama al redactar una alerta, para las traducciones. Los mensajes son texto plano en todas partes: Slack recibe bloques de texto plano, Discord su Markdown escapado y Telegram ningún formato. Para una redacción propia, implementa `alerts.Writer`.

## Consulta también {#see-also}

- [El middleware](middleware.md#alerts-after-the-response).
- [Cómo funciona](how-it-works.md#events): los eventos que hay detrás de las alertas.
