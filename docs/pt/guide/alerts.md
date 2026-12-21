# Alertas {#alerts}

[Toda a documentação](README.md)

O pacote `alerts` envia alertas de banimento ao Slack, ao Discord e ao Telegram por meio de qualquer `contracts.HTTPClient` (um `*http.Client` serve), com proteção contra inundação de mensagens, e pode retê-los até que o seu handler tenha retornado.

## Como configurar {#setting-it-up}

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

Em seguida, passe `deferred` ao [middleware](middleware.md) como `Options.Alerts`: os alertas de uma requisição são enviados depois que o seu handler retorna e o middleware descarrega a resposta, de modo que o visitante já recebe a página antes de os canais serem chamados. Sem o middleware, chame `deferred.Begin(ctx)` antes do firewall e, depois que a resposta for escrita, chame `http.NewResponseController(w).Flush()` e então `deferred.Send(ctx)`. O net/http mantém uma resposta pequena no buffer até o handler retornar; sem esse flush, o cliente fica esperando pelos canais.

## Canais {#channels}

- `alerts.FromSettings` cria apenas os canais que você configurou: uma configuração vazia ou ausente deixa o respectivo canal de fora. Uma configuração malformada (uma URL `http://`, um token com erro de digitação) também fica de fora e é informada ao argumento `report` ou registrada em log; os demais canais e a requisição seguem normalmente. O Telegram precisa tanto do token quanto do chat id; `telegram_api_base` o aponta para o seu próprio servidor da Bot API.
- Mantenha as URLs de webhook e o token do bot fora do seu código: eles são segredos. Os remetentes os guardam em um `alerts.Secret`, que nunca os exibe (`fmt` e `slog` mostram um marcador, e as codificações JSON, texto e gob o recusam), e os erros que retornam nunca os citam.
- Para outro serviço, implemente `alerts.Sender` e passe-o a `alerts.NewChannels`. Para publicar por meio de outro cliente HTTP, implemente `alerts.WebhookPoster`.
- Para testar os canais, envie uma mensagem de teste: escreva-a com `composer.Test(time.Now())`; em seguida, `channels.Send(ctx, alert)` retorna o `Delivery` de cada canal, com o respectivo erro quando o envio falhou.
- O Discord não menciona ninguém, não importa o que o texto diga. O Telegram não tem essa opção: um `@username` no nome do seu site notifica esse membro.

## Tipos {#kinds}

Por padrão, `BanAlertsConfig.Kinds` inclui apenas banimentos permanentes (`enums.AlertKindBanEscalated`), como no PHP. Os outros são `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` e `AlertKindStageBan`.

`alerts.Unthrottled` envia o alerta de cada banimento, de modo que uma enxurrada de banimentos inundaria os canais. Use-o apenas para tipos que não podem ser causados por uma enxurrada, como somente banimentos manuais.

## A limitação de envio {#the-throttle}

- Com `alerts.Throttled`, cada tipo envia no máximo um alerta por janela (10 minutos por padrão) e, depois, "mais N banimentos durante este período" junto com o primeiro alerta de uma janela posterior.
- A limitação faz a contagem no armazenamento de contadores, então todos os servidores que o compartilham compartilham também o limite. As janelas são fixas e seguem o relógio (10:00, 10:10, ...), não o primeiro banimento. Duas limitações no mesmo armazenamento compartilham as contagens: dê a cada uma o seu próprio `Scope`.
- O resumo de uma janela é enviado com o primeiro alerta de uma janela posterior; para enviá-lo mesmo quando nenhum banimento vier em seguida, chame `send.Flush(ctx)` a partir de uma tarefa agendada pelo menos uma vez por janela, montada da mesma forma que nas requisições (o mesmo armazenamento, `Window`, `Scope` e tipos). Um resumo aguarda seis janelas (uma hora) por isso; aumente `Lookback` para mantê-lo por mais tempo.
- Quando o armazenamento falha, nenhum alerta é enviado (enviar sem a contagem poderia inundar os canais); a falha é informada.
- Nada é reenviado. Uma falha vai para `BanAlertsConfig.Report`, ou para o logger, indicando o canal e o que o serviço respondeu, nunca um segredo.

## Redação das mensagens {#wording}

`alerts.ComposerConfig` recebe o nome e o endereço do site, o fuso horário e `Messages` (com as mesmas chaves de `alerts.DefaultMessages()`) ou uma `MessagesFunc` chamada quando um alerta é escrito, para traduções. As mensagens são texto simples em todos os canais: o Slack recebe blocos de texto simples, o Discord recebe o texto com o Markdown escapado e o Telegram, sem formatação. Para uma redação própria, implemente `alerts.Writer`.

## Veja também {#see-also}

- [O middleware](middleware.md#alerts-after-the-response).
- [Como funciona](how-it-works.md#events): os eventos por trás dos alertas.
