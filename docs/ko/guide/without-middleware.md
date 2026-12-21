# 미들웨어 없이 사용하기 {#without-the-middleware}

[전체 문서](README.md)

`middleware` 패키지는 얇은 계층이며, 이 패키지가 하는 모든 일은 공개 API로 이루어집니다. 다른 응답이 필요할 때(API용 JSON, 프레임워크 자체 페이지, 일부 라우트에서만 챌린지 표시 등)는 방문자를 직접 만들고 검사한 뒤 판정에 따라 처리하면 됩니다. 이 페이지에서는 그러한 핸들러를 먼저 보여 주고, 이어서 미들웨어가 대신 연결해 주지 않는 요소인 알림, 엣지 동기화, 예약된 정리 작업을 다룹니다. 이 페이지의 코드는 테스트(`docs_examples_test.go`)와 함께 컴파일되므로 항상 API와 일치합니다.

## 직접 작성하는 핸들러 {#a-handler-of-your-own}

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

- 단계, 저장소, 방화벽은 요청마다 만들지 말고 시작 시점에 한 번만 만드세요. 모두 동시에 사용해도 안전합니다.
- 판정은 `IsAllowed()`로 확인하세요. 어떤 단계도 판정하지 않은 요청은 사유가 비어 있는 허용으로 처리됩니다.
- `ResolveChallenge`는 `Passed`, `Failed` 또는 `Denied`(그사이 해당 주소가 영구 차단됨)를 반환합니다. 오류가 반환되면 저장소에 장애가 발생했다는 뜻이므로, 방문자를 통과시키지 말고 503으로 응답하세요.
- SQL 저장소는 가져온(import) 임의의 `database/sql` 드라이버를 통해 MySQL, MariaDB, PostgreSQL, SQLite에서 동작하며, 테이블 접두사는 `NewDatabase`의 세 번째 인수입니다. [저장소](storage.md)를 참고하세요.
- 쿠키 필터를 사용할 때는 페이지의 `<head>`에 `cookieFilter.Script(nonce)`를 출력하세요.
- API에서는 판정의 액션과 `VisibleContext()`(`retry_after`, `position`)를 담아 JSON으로 응답하고, `Context()`는 절대 노출하지 마세요.

## 알림 {#alerts}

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

채널, 빈도 제한, 그리고 각 요소가 어떻게 실패하는지는 [알림](alerts.md)을 참고하세요. 미들웨어 없이 사용할 때는 검사 전에 `deferred.Begin(ctx)`를 호출하고, 응답을 작성한 뒤 `Begin`이 반환한 컨텍스트로 `deferred.Send(ctx)`를 호출하세요.

## 엣지 방화벽 {#edge-firewall}

사이트와 같은 규칙 저장소를 사용하여 cron에서, 예를 들어 5분마다 실행하세요.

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

각 프로바이더의 설정 방법은 [엣지 방화벽](edge-firewalls.md)을 참고하세요.

## 예약된 정리 {#scheduled-clean-up}

만료된 규칙, 오래된 로그, 만료된 카운터는 요청 처리 중에 제거되지 않습니다. 서버 한 대에서 예약 작업으로 다음을 실행하세요.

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

## 참고 {#see-also}

- [작동 방식](how-it-works.md): 단계와 판정.
- [구성](configuration.md): 런타임 설정과 액션.
