# Không dùng middleware {#without-the-middleware}

[Tất cả tài liệu](README.md)

Package `middleware` chỉ là một lớp mỏng: mọi thứ nó làm đều là API công khai. Khi bạn cần một phản hồi khác (JSON cho API, các trang riêng của framework bạn dùng, thử thách chỉ trên một số route), hãy tự tạo đối tượng khách truy cập, kiểm tra nó và xử lý theo phán quyết. Trang này trình bày một handler như vậy, sau đó là những phần mà middleware không tự kết nối giúp bạn: cảnh báo, đồng bộ với tầng biên và việc dọn dẹp định kỳ. Mã nguồn trên trang này được biên dịch cùng với các bài kiểm thử (`docs_examples_test.go`), nên luôn khớp với API.

## Handler của riêng bạn {#a-handler-of-your-own}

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

- Hãy tạo các bước, các kho lưu trữ và tường lửa một lần khi khởi động, không phải trên mỗi yêu cầu; chúng an toàn khi dùng đồng thời.
- Kiểm tra phán quyết bằng `IsAllowed()`; một yêu cầu không được bước nào quyết định là một phán quyết cho phép với lý do rỗng.
- `ResolveChallenge` trả về `Passed`, `Failed` hoặc `Denied` (trong lúc đó địa chỉ đã bị cấm vĩnh viễn). Lỗi trả về nghĩa là một kho lưu trữ gặp sự cố: hãy trả về 503 thay vì cho khách truy cập đi qua.
- Các kho lưu trữ SQL hoạt động với MySQL, MariaDB, PostgreSQL và SQLite thông qua bất kỳ driver `database/sql` nào bạn import; tiền tố bảng là đối số thứ ba của `NewDatabase`. Xem [Bộ lưu trữ](storage.md).
- Khi dùng bộ lọc cookie, hãy in `cookieFilter.Script(nonce)` vào phần `<head>` của các trang.
- Với API, hãy trả về JSON gồm hành động của phán quyết và `VisibleContext()` (`retry_after`, `position`), không bao giờ dùng `Context()` của nó.

## Cảnh báo {#alerts}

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

Xem [Cảnh báo](alerts.md) để biết về các kênh, cơ chế chống ngập thông báo và cách xử lý khi từng phần gặp lỗi. Khi không dùng middleware, hãy gọi `deferred.Begin(ctx)` trước khi kiểm tra và `deferred.Send(ctx)` sau khi phản hồi đã được ghi, với context mà `Begin` trả về.

## Tường lửa biên {#edge-firewall}

Chạy từ cron, chẳng hạn năm phút một lần, với cùng kho lưu trữ quy tắc mà trang web của bạn đang dùng:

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

Xem [Tường lửa biên](edge-firewalls.md) để biết cách thiết lập cho từng nhà cung cấp.

## Dọn dẹp định kỳ {#scheduled-clean-up}

Các quy tắc đã hết hạn, nhật ký cũ và bộ đếm đã hết hạn không được xóa trong quá trình xử lý yêu cầu. Hãy chạy từ một tác vụ định kỳ, trên một máy chủ duy nhất:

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

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md): các bước và các phán quyết.
- [Cấu hình](configuration.md): cài đặt khi chạy và các hành động.
