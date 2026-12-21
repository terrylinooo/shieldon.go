# Alertes {#alerts}

[Toute la documentation](README.md)

Le paquet `alerts` envoie des alertes de bannissement vers Slack, Discord et Telegram au moyen de n'importe quel `contracts.HTTPClient` (un `*http.Client` en est un), avec une protection contre la saturation, et peut les retenir jusqu'au retour de votre handler (gestionnaire).

## Mise en place {#setting-it-up}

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

Passez ensuite `deferred` au [middleware](middleware.md) sous la forme `Options.Alerts` : les alertes d'une requête partent une fois votre handler revenu, après que le middleware a vidé le tampon de la réponse, de sorte que le visiteur reçoit la page avant que les canaux ne soient appelés. Sans le middleware, appelez `deferred.Begin(ctx)` avant le pare-feu puis, une fois la réponse écrite, `http.NewResponseController(w).Flush()` suivi de `deferred.Send(ctx)` : net/http conserve une petite réponse dans son tampon jusqu'au retour du handler, si bien que, sans ce vidage, le client attend les canaux.

## Canaux {#channels}

- `alerts.FromSettings` ne construit que les canaux que vous avez configurés : un paramètre vide ou absent exclut son canal. Un paramètre mal formé (une URL `http://`, un jeton comportant une faute de frappe) est lui aussi écarté, puis signalé à son argument `report` ou journalisé ; les autres canaux et la requête poursuivent leur cours. Telegram exige à la fois son jeton et l'identifiant de discussion ; `telegram_api_base` le dirige vers votre propre serveur Bot API.
- Ne placez ni les URL de webhook ni le jeton du bot dans votre code : ce sont des secrets. Les expéditeurs les conservent dans un `alerts.Secret`, qui ne les affiche jamais (`fmt` et `slog` affichent un texte de substitution, et les encodages JSON, texte et gob le refusent), et les erreurs qu'ils renvoient ne les citent jamais.
- Pour un autre service, implémentez `alerts.Sender` et passez-le à `alerts.NewChannels`. Pour publier au moyen d'un autre client HTTP, implémentez `alerts.WebhookPoster`.
- Pour vérifier les canaux, envoyez un message de test : rédigez-le avec `composer.Test(time.Now())`, puis `channels.Send(ctx, alert)` renvoie la `Delivery` de chaque canal, accompagnée de son erreur en cas d'échec.
- Discord ne mentionne personne, quel que soit le texte. Telegram ne dispose pas d'un tel réglage : un `@username` dans le nom de votre site notifie ce membre.

## Types {#kinds}

Par défaut, `BanAlertsConfig.Kinds` se limite aux bannissements permanents (`enums.AlertKindBanEscalated`), comme en PHP. Les autres types sont `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` et `AlertKindStageBan`.

`alerts.Unthrottled` envoie l'alerte de chaque bannissement, si bien qu'une avalanche de bannissements submergerait les canaux. Ne l'utilisez que pour des types qu'une avalanche ne peut pas provoquer, comme les seuls bannissements manuels.

## La protection contre la saturation {#the-throttle}

- Avec `alerts.Throttled`, un type envoie au plus une alerte par fenêtre (10 minutes par défaut), puis « N bannissements supplémentaires pendant cette période » avec la première alerte d'une fenêtre ultérieure.
- La protection compte dans le dépôt de compteurs, de sorte que tous les serveurs qui le partagent partagent la limite. Les fenêtres sont fixes et suivent l'horloge (10 h 00, 10 h 10, ...), et non le premier bannissement. Deux protections sur un même dépôt partagent leurs comptes : attribuez à chacune son propre `Scope`.
- Le récapitulatif d'une fenêtre part avec la première alerte d'une fenêtre ultérieure ; pour l'envoyer même lorsqu'aucun bannissement ne suit, appelez `send.Flush(ctx)` depuis une tâche planifiée au moins une fois par fenêtre, avec un `send` construit comme celui des requêtes (même dépôt, même `Window`, même `Scope` et mêmes types). Un récapitulatif attend pour cela six fenêtres (une heure) ; augmentez `Lookback` pour le conserver plus longtemps.
- Lorsque le dépôt échoue, aucune alerte n'est envoyée (envoyer sans le compte risquerait de submerger les canaux) ; l'échec est signalé.
- Rien n'est réessayé. Un échec est transmis à `BanAlertsConfig.Report`, ou au journal, en nommant le canal et la réponse du service, jamais un secret.

## Formulation {#wording}

`alerts.ComposerConfig` reçoit le nom et l'adresse du site, le fuseau horaire, ainsi que `Messages` (avec les mêmes clés que `alerts.DefaultMessages()`) ou une `MessagesFunc` appelée lors de la rédaction d'une alerte, pour les traductions. Les messages sont en texte brut partout : Slack reçoit des blocs de texte brut, Discord voit son Markdown échappé et Telegram ne reçoit aucune mise en forme. Pour une formulation qui vous soit propre, implémentez `alerts.Writer`.

## Voir aussi {#see-also}

- [Le middleware](middleware.md#alerts-after-the-response).
- [Comment ça fonctionne](how-it-works.md#events) : les événements à l'origine des alertes.
