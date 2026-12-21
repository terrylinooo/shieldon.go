# Middleware olmadan {#without-the-middleware}

[Tüm dokümantasyon](README.md)

`middleware` paketi ince bir katmandır: yaptığı her şey herkese açık API'dir. Başka bir yanıta ihtiyaç duyduğunuzda (bir API için JSON, framework'ünüzün kendi sayfaları, yalnızca bazı rotalarda doğrulama (challenge) gibi), ziyaretçiyi kendiniz oluşturun, denetleyin ve karara göre kendiniz harekete geçin. Bu sayfa böyle bir handler (işleyici) gösterir, ardından middleware'in sizin için bağlamadığı parçaları ele alır: uyarılar, uç senkronizasyonu ve zamanlanmış temizleme. Bu sayfadaki kod testlerle birlikte derlenir (`docs_examples_test.go`), böylece API ile her zaman uyumlu kalır.

## Kendi handler'ınız {#a-handler-of-your-own}

```go
conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
if err != nil {
	log.Fatal(err)
}
clk := clock.System{}
ruleStore := sqlstore.NewRuleRepository(db, clk)
counters := sqlstore.NewCounterStore(db, clk)

perSecond, perMinute := 5, 60
limits := filters.DefaultFrequencyConfig()
limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(checks.NewRuleListRule(ruleStore, clk, nil), frequency)
bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))
// List your load balancer or CDN here, or the client is r.RemoteAddr.
visitors, err := httpx.NewVisitorFactory(nil)
if err != nil {
	log.Fatal(err)
}
image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
if err != nil {
	log.Fatal(err)
}
resolve := actions.NewResolveChallenge(ruleStore, pipeline, nil, nil)

handler := func(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	visitor, err := visitors.FromRequest(r, "")
	if err != nil {
		http.Error(w, "Service unavailable.", http.StatusServiceUnavailable)
		return
	}
	verdict, err := firewall.Inspect(ctx, visitor)
	if err != nil {
		http.Error(w, "Service unavailable.", http.StatusServiceUnavailable)
		return
	}
	switch {
	case verdict.Action() == enums.ActionChallenge:
		retry := false
		if r.Method == http.MethodPost && r.ParseForm() == nil && r.PostForm.Has("shieldon_challenge") {
			outcome, err := resolve.Resolve(ctx, visitor, image, r.PostForm)
			if err != nil {
				http.Error(w, "Service unavailable.", http.StatusServiceUnavailable)
				return
			}
			if outcome == enums.ChallengeOutcomePassed {
				http.Redirect(w, r, r.URL.RequestURI(), http.StatusSeeOther)
				return
			}
			retry = true
		}
		form, err := image.Form(ctx, visitor, captcha.FormOptions{Locale: "en", Retry: retry})
		if err != nil {
			http.Error(w, "Service unavailable.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `<form method="post"><input type="hidden" name="shieldon_challenge" value="1">`, form, `<button>Continue</button></form>`)
	case !verdict.IsAllowed():
		if seconds, ok := verdict.VisibleContext()[inspection.ContextRetryAfter].(int); ok {
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
		}
		status := http.StatusForbidden
		if verdict.Action() == enums.ActionQueue {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, "Access denied.", status)
	default:
		fmt.Fprint(w, "your application")
	}
}
log.Fatal(http.ListenAndServe(":8080", http.HandlerFunc(handler)))
```

- Aşamaları, depoları ve güvenlik duvarını her istekte değil, başlangıçta bir kez oluşturun; eşzamanlı kullanım için güvenlidirler.
- Bir kararı `IsAllowed()` ile sınayın; hiçbir aşamanın karar vermediği bir istek, nedeni boş olan bir izindir (allow).
- `ResolveChallenge`, `Passed`, `Failed` veya `Denied` döndürür (sonuncusu, adresin bu arada kalıcı olarak yasaklandığı anlamına gelir). Döndürdüğü hata bir deponun başarısız olduğunu gösterir: ziyaretçiyi geçirmek yerine 503 ile yanıt verin.
- SQL depoları, içe aktardığınız herhangi bir `database/sql` sürücüsü aracılığıyla MySQL, MariaDB, PostgreSQL ve SQLite ile çalışır; tablo öneki `NewDatabase` fonksiyonunun üçüncü argümanıdır. Bkz. [Depolama](storage.md).
- Çerez filtresini kullanıyorsanız `cookieFilter.Script(nonce)` çıktısını sayfalarınızın `<head>` bölümüne yazdırın.
- Bir API için kararın eylemini ve `VisibleContext()` değerini (`retry_after`, `position`) içeren bir JSON ile yanıt verin; `Context()` değerini asla döndürmeyin.

## Uyarılar {#alerts}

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

Kanallar, taşma koruması ve hangi hatanın nasıl ele alındığı için [Uyarılar](alerts.md) sayfasına bakın. Middleware olmadan, denetimden önce `deferred.Begin(ctx)` çağrısını, yanıt yazıldıktan sonra da `Begin` tarafından döndürülen bağlamla `deferred.Send(ctx)` çağrısını yapın.

## Uç güvenlik duvarı {#edge-firewall}

Sitenizle aynı kural deposunu kullanarak cron üzerinden, örneğin beş dakikada bir çalıştırın:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

Her sağlayıcının kurulumu için [Uç güvenlik duvarları](edge-firewalls.md) sayfasına bakın.

## Zamanlanmış temizleme {#scheduled-clean-up}

Süresi dolmuş kurallar, eski günlükler ve süresi dolmuş sayaçlar istekler sırasında kaldırılmaz. Bunları tek bir sunucuda, zamanlanmış bir görevden temizleyin:

```go
retention := 30 // days of logs to keep; nil keeps them all
pruned, err := actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &retention)
if err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
_ = pruned // the counts, also dispatched as events.ExpiredPruned
```

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md): aşamalar ve kararlar.
- [Yapılandırma](configuration.md): çalışma zamanı ayarları ve eylemler.
