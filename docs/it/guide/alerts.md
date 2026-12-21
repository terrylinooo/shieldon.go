# Avvisi {#alerts}

[Tutta la documentazione](README.md)

Il package `alerts` invia avvisi sui ban a Slack, Discord e Telegram tramite qualsiasi `contracts.HTTPClient` (un `*http.Client` lo è), con protezione dai flood, e può trattenerli finché il tuo handler non ha terminato.

## Configurazione {#setting-it-up}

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

Passa poi `deferred` al [middleware](middleware.md) come `Options.Alerts`: gli avvisi di una richiesta partono dopo che il tuo handler ha terminato e il middleware ha inviato la risposta, così il visitatore riceve la pagina prima che vengano contattati i canali. Senza il middleware, chiama `deferred.Begin(ctx)` prima del firewall e, una volta scritta la risposta, `http.NewResponseController(w).Flush()` e poi `deferred.Send(ctx)`: net/http trattiene una risposta piccola nel suo buffer finché l'handler non termina, quindi senza il flush il client resta in attesa dei canali.

## Canali {#channels}

- `alerts.FromSettings` crea solo i canali che hai configurato: un'impostazione vuota o assente esclude il relativo canale. Anche un'impostazione non valida (un URL `http://`, un token con un errore di battitura) viene esclusa e segnalata al suo argomento `report`, oppure registrata nei log; gli altri canali e la richiesta proseguono normalmente. Telegram richiede sia il token sia il chat id; `telegram_api_base` lo indirizza verso un tuo server Bot API.
- Tieni gli URL dei webhook e il token del bot fuori dal codice: sono segreti. I sender li conservano in un `alerts.Secret`, che non li stampa mai (`fmt` e `slog` mostrano un segnaposto, mentre la codifica JSON, testuale e gob lo rifiuta), e gli errori che restituiscono non li citano mai.
- Per un altro servizio, implementa `alerts.Sender` e passalo ad `alerts.NewChannels`. Per pubblicare tramite un altro client HTTP, implementa `alerts.WebhookPoster`.
- Per verificare i canali, invia un messaggio di prova: componilo con `composer.Test(time.Now())`, poi `channels.Send(ctx, alert)` restituisce la `Delivery` di ciascun canale, con il relativo errore in caso di fallimento.
- Discord non menziona nessuno, qualunque cosa dica il testo. Telegram non ha un'opzione equivalente: un `@username` nel nome del tuo sito invia una notifica a quel membro.

## Tipi {#kinds}

`BanAlertsConfig.Kinds` include per impostazione predefinita solo i ban permanenti (`enums.AlertKindBanEscalated`), come in PHP. Gli altri tipi sono `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` e `AlertKindStageBan`.

`alerts.Unthrottled` invia l'avviso di ogni ban, quindi un'ondata di ban inonderebbe i canali. Usalo solo per tipi che un flood non può generare, ad esempio i soli ban manuali.

## La protezione dai flood {#the-throttle}

- Con `alerts.Throttled`, ogni tipo invia al massimo un avviso per finestra (10 minuti per impostazione predefinita), poi «N ban in più durante questo periodo» insieme al primo avviso di una finestra successiva.
- La protezione dai flood conta nello store dei contatori, quindi tutti i server che lo condividono condividono anche il limite. Le finestre sono fisse e seguono l'orologio (10:00, 10:10, ...), non il primo ban. Due protezioni sullo stesso store condividono i conteggi: assegna a ciascuna il proprio `Scope`.
- Il riepilogo di una finestra parte con il primo avviso di una finestra successiva; per inviarlo anche quando non segue alcun ban, chiama `send.Flush(ctx)` da un job pianificato almeno una volta per finestra, costruito come lo costruiscono le richieste (stesso store, `Window`, `Scope` e tipi). Un riepilogo attende questa chiamata per sei finestre (un'ora); aumenta `Lookback` per conservarlo più a lungo.
- Quando lo store non risponde, non viene inviato alcun avviso (inviare senza il conteggio potrebbe inondare i canali); l'errore viene segnalato.
- Nessun invio viene ritentato. Un errore viene passato a `BanAlertsConfig.Report`, oppure al logger, indicando il canale e la risposta del servizio, mai un segreto.

## Testo dei messaggi {#wording}

`alerts.ComposerConfig` accetta il nome e l'indirizzo del sito, il fuso orario e `Messages` (con le chiavi di `alerts.DefaultMessages()`) oppure una `MessagesFunc` chiamata quando viene composto un avviso, per le traduzioni. I messaggi sono sempre testo semplice: Slack riceve blocchi di testo semplice, Discord il testo con il Markdown in escape, Telegram nessuna formattazione. Per un testo personalizzato, implementa `alerts.Writer`.

## Vedi anche {#see-also}

- [Il middleware](middleware.md#alerts-after-the-response).
- [Come funziona](how-it-works.md#events): gli eventi alla base degli avvisi.
