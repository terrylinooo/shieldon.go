# من دون البرمجية الوسيطة {#without-the-middleware}

[كل التوثيق](README.md)

الحزمة `middleware` طبقة رقيقة: فكل ما تفعله متاح عبر واجهة برمجية عامة. وعندما تحتاج إلى استجابة مختلفة (JSON لواجهة API، أو الصفحات الخاصة بإطار عملك، أو تحدٍّ على بعض المسارات فقط)، فابنِ الزائر بنفسك، وافحصه، وتصرّف وفق الحكم. تعرض هذه الصفحة معالِجًا (Handler) من هذا النوع، ثم الأجزاء التي لا تربطها البرمجية الوسيطة (Middleware) نيابةً عنك: التنبيهات، والمزامنة مع الحافة، والتنظيف المجدول. يُصرَّف الكود الوارد في هذه الصفحة مع الاختبارات (`docs_examples_test.go`)، لذا يبقى متوافقًا مع الواجهة البرمجية.

## معالِج من إنشائك {#a-handler-of-your-own}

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

- ابنِ المراحل والمخازن وجدار الحماية مرة واحدة عند بدء التشغيل، لا مع كل طلب؛ فهي آمنة للاستخدام المتزامن.
- اختبر الحكم باستدعاء `IsAllowed()`؛ فالطلب الذي لا تحسمه أي مرحلة يُعدّ سماحًا بسبب فارغ.
- تُرجع `ResolveChallenge` إحدى القيم `Passed` أو `Failed` أو `Denied` (أي أن العنوان حُظر نهائيًا في هذه الأثناء). أما الخطأ الذي تُرجعه فيعني أن أحد المخازن قد فشل: فأجب بـ 503 بدلًا من السماح للزائر بالمرور.
- تعمل مخازن SQL مع MySQL وMariaDB وPostgreSQL وSQLite عبر أي مشغّل `database/sql` تستورده؛ وبادئة الجداول هي الوسيط الثالث للدالة `NewDatabase`. راجع [التخزين](storage.md).
- عند استخدام مرشّح ملف تعريف الارتباط، اطبع `cookieFilter.Script(nonce)` داخل `<head>` في صفحاتك.
- في واجهة API، أجب بـ JSON يحوي إجراء الحكم و`VisibleContext()` (`retry_after` و`position`)، ولا تُرجع `Context()` أبدًا.

## التنبيهات {#alerts}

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

راجع [التنبيهات](alerts.md) لمعرفة القنوات، وآلية الحدّ من الإرسال، وكيف يتصرف كل جزء عند الفشل. ومن دون البرمجية الوسيطة، استدعِ `deferred.Begin(ctx)` قبل الفحص، ثم `deferred.Send(ctx)` بعد كتابة الاستجابة، مستخدمًا السياق الذي أرجعته `Begin`.

## جدار الحماية الطرفي {#edge-firewall}

شغّله من cron، كل خمس دقائق مثلًا، مع مخزن القواعد نفسه الذي يستخدمه موقعك:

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

راجع [جدران الحماية الطرفية](edge-firewalls.md) لمعرفة طريقة إعداد كل مزوّد.

## التنظيف المجدول {#scheduled-clean-up}

لا تُزال القواعد المنتهية، والسجلات القديمة، والعدّادات المنتهية أثناء معالجة الطلبات. لذا نفّذ ما يلي من مهمة مجدولة، على خادم واحد:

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

## انظر أيضًا {#see-also}

- [كيف يعمل](how-it-works.md): المراحل والأحكام.
- [الإعدادات](configuration.md): إعدادات وقت التشغيل والإجراءات.
