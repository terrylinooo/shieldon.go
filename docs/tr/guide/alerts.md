# Uyarılar {#alerts}

[Tüm dokümantasyon](README.md)

`alerts` paketi, yasaklama uyarılarını herhangi bir `contracts.HTTPClient` (bir `*http.Client` de bunlardan biridir) üzerinden, taşma korumasıyla birlikte Slack, Discord ve Telegram'a gönderir. Uyarıları handler'ınız (işleyiciniz) dönene kadar bekletebilir.

## Kurulum {#setting-it-up}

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

Ardından `deferred` değerini [middleware'e (ara yazılım)](middleware.md) `Options.Alerts` olarak verin. Böylece bir isteğin uyarıları, handler'ınız döndükten ve middleware yanıtı gönderdikten (flush) sonra yola çıkar ve ziyaretçi, kanallar çağrılmadan önce sayfayı almış olur. Middleware kullanmıyorsanız güvenlik duvarından önce `deferred.Begin(ctx)` çağırın. Yanıt yazıldıktan sonra önce `http.NewResponseController(w).Flush()`, ardından `deferred.Send(ctx)` çağırın. net/http küçük bir yanıtı handler dönene kadar arabelleğinde tutar; bu yüzden flush yapılmazsa istemci kanalların işini bitirmesini bekler.

## Kanallar {#channels}

- `alerts.FromSettings` yalnızca yapılandırdığınız kanalları oluşturur: boş veya eksik bir ayar, ilgili kanalın dışarıda kalması anlamına gelir. Hatalı biçimlendirilmiş bir ayar (örneğin bir `http://` URL'si ya da yazım hatası içeren bir token) da dışarıda bırakılır ve `report` argümanına bildirilir ya da günlüğe yazılır. Diğer kanallar ve istek bundan etkilenmeden çalışmaya devam eder. Telegram için hem token hem de sohbet kimliği (chat id) gerekir. `telegram_api_base` ile Telegram'ı kendi Bot API sunucunuza yönlendirebilirsiniz.
- Webhook URL'lerini ve bot token'ını kodunuzda tutmayın, çünkü bunlar gizli bilgilerdir. Göndericiler bunları, içeriğini asla yazdırmayan bir `alerts.Secret` içinde saklar: `fmt` ve `slog` yalnızca bir yer tutucu gösterir, JSON, metin ve gob kodlaması ise bu değeri kodlamayı reddeder. Göndericilerin döndürdüğü hatalar da bu bilgileri hiçbir zaman içermez.
- Başka bir servis için `alerts.Sender` arayüzünü uygulayın ve `alerts.NewChannels` fonksiyonuna verin. Başka bir HTTP istemcisi üzerinden göndermek için `alerts.WebhookPoster` arayüzünü uygulayın.
- Kanalları denetlemek için bir test mesajı gönderin. Mesajı `composer.Test(time.Now())` ile oluşturun; ardından `channels.Send(ctx, alert)` her kanalın `Delivery` değerini döndürür. Başarısız olan kanallar için hata da bu değerde yer alır.
- Metinde ne yazarsa yazsın Discord kimseyi etiketlemez (ping). Telegram'da ise böyle bir ayar yoktur: sitenizin adında bir `@username` geçiyorsa o üyeye bildirim gider.

## Türler {#kinds}

`BanAlertsConfig.Kinds`, PHP'de olduğu gibi varsayılan olarak yalnızca kalıcı yasaklamaları (`enums.AlertKindBanEscalated`) kapsar. Diğer türler şunlardır: `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` ve `AlertKindStageBan`.

`alerts.Unthrottled` her yasaklama için uyarı gönderir. Bu nedenle bir yasaklama seli, kanalları da uyarılara boğar. Bunu yalnızca bir selin oluşamayacağı türler için kullanın; örneğin yalnızca manuel yasaklamalar için.

## Taşma koruması {#the-throttle}

- `alerts.Throttled` ile her tür, pencere başına (varsayılan olarak 10 dakika) en fazla bir uyarı gönderir. Aradaki yasaklamalar, sonraki bir pencerenin ilk uyarısıyla birlikte "bu süre içinde N yasaklama daha" iletisi olarak bildirilir.
- Taşma koruması sayımı sayaç deposunda tutar. Böylece aynı depoyu paylaşan tüm sunucular aynı sınırı da paylaşır. Pencereler sabittir ve ilk yasaklamaya göre değil, saate göre belirlenir (10:00, 10:10, ...). Aynı depoyu kullanan iki taşma koruması sayılarını da paylaşır; bunu önlemek için her birine ayrı bir `Scope` verin.
- Bir pencerenin özeti, sonraki bir pencerenin ilk uyarısıyla birlikte gönderilir. Ardından yeni bir yasaklama gelmese bile özetin gönderilmesini istiyorsanız, zamanlanmış bir görevden pencere başına en az bir kez `send.Flush(ctx)` çağırın. Bu görevi, isteklerin kurduğu yapıyla aynı biçimde kurun (aynı depo, `Window`, `Scope` ve türler). Bir özet bunun için altı pencere (bir saat) bekler; daha uzun süre tutmak için `Lookback` değerini artırın.
- Depo erişimi başarısız olursa hiçbir uyarı gönderilmez, çünkü sayım olmadan göndermek kanalları uyarılara boğabilir. Bu durumda hata bildirilir.
- Hiçbir gönderim yeniden denenmez. Hatalar `BanAlertsConfig.Report`'a ya da logger'a (günlükleyiciye) iletilir. Bu bildirimde ilgili kanalın adı ve servisin verdiği yanıt yer alır; gizli bilgiler ise hiçbir zaman yer almaz.

## Metinler {#wording}

`alerts.ComposerConfig` sitenin adını ve adresini, saat dilimini ve `Messages` değerini (anahtarları `alerts.DefaultMessages()` ile aynıdır) alır. Çeviriler için `Messages` yerine, bir uyarı yazılırken çağrılan bir `MessagesFunc` de verebilirsiniz. Mesajlar her kanalda düz metindir: Slack düz metin blokları alır, Discord'a giden metinde Markdown kaçışlanır (escape), Telegram'a ise biçimlendirme olmadan gönderilir. Kendi metinlerinizi oluşturmak için `alerts.Writer` arayüzünü uygulayın.

## Ayrıca bkz. {#see-also}

- [Middleware (ara yazılım)](middleware.md#alerts-after-the-response).
- [Nasıl çalışır](how-it-works.md#events): uyarıların dayandığı olaylar.
