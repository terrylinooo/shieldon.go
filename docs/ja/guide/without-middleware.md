# ミドルウェアを使わない場合 {#without-the-middleware}

[すべてのドキュメント](README.md)

`middleware` パッケージは薄いレイヤーにすぎず、その処理はすべて公開 API で実現されています。別のレスポンス（API 向けの JSON、フレームワーク独自のページ、一部のルートだけでのチャレンジなど）が必要な場合は、訪問者を構築して検査し、判定に応じた処理を自分で行ってください。このページでは、そのようなハンドラーの例に続いて、ミドルウェアが自動では組み込まない要素（アラート、エッジ同期、定期的なクリーンアップ）を紹介します。このページのコードはテスト（`docs_examples_test.go`）と一緒にコンパイルされるため、常に API と整合した状態に保たれています。

## 独自のハンドラー {#a-handler-of-your-own}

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

- ステージ、ストア、ファイアウォールはリクエストごとではなく、起動時に一度だけ構築してください。これらは並行して使用しても安全です。
- 判定は `IsAllowed()` で確認します。どのステージも判定を下さなかったリクエストは、理由が空の許可（allow）になります。
- `ResolveChallenge` は `Passed`、`Failed`、または `Denied`（その間にアドレスが永久 BAN された場合）を返します。エラーが返された場合はストアに障害が発生したことを意味するため、訪問者を通過させずに 503 を返してください。
- SQL ストアは、インポートした任意の `database/sql` ドライバーを通じて MySQL、MariaDB、PostgreSQL、SQLite で動作します。テーブルプレフィックスは `NewDatabase` の第 3 引数です。[ストレージ](storage.md)を参照してください。
- Cookie フィルターを使用する場合は、ページの `<head>` 内に `cookieFilter.Script(nonce)` を出力してください。
- API の場合は、判定のアクションと `VisibleContext()`（`retry_after`、`position`）を含む JSON を返してください。`Context()` は決して返さないでください。

## アラート {#alerts}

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

チャネル、スロットリング、各障害時の挙動については[アラート](alerts.md)を参照してください。ミドルウェアを使わない場合は、検査の前に `deferred.Begin(ctx)` を呼び出し、レスポンスを書き込んだ後に、`Begin` が返したコンテキストを渡して `deferred.Send(ctx)` を呼び出してください。

## エッジファイアウォール {#edge-firewall}

サイトと同じルールストアを使って、cron から（たとえば 5 分ごとに）実行します：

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

各プロバイダーの設定については[エッジファイアウォール](edge-firewalls.md)を参照してください。

## 定期的なクリーンアップ {#scheduled-clean-up}

期限切れのルール、古いログ、期限切れのカウンターは、リクエスト処理時には削除されません。1 台のサーバー上で、スケジュールされたジョブから実行してください：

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

## 関連項目 {#see-also}

- [仕組み](how-it-works.md)：ステージと判定。
- [設定](configuration.md)：実行時設定とアクション。
