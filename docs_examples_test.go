package shieldon_test

// The examples of docs/guide/without-middleware.md and docs/guide/configuration.md, compiled
// with the tests so the docs cannot drift from the API. They are not run
// (no Output comment): they need a database, the network and secrets.

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/probes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// Example_frontController acts on the verdict by hand, without package
// middleware (docs/guide/without-middleware.md, "A handler of your own").
func Example_frontController() {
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
}

// Example_honeypot makes the trap file once and bans whoever requests a
// trap (docs/guide/honeypot.md).
func Example_honeypot() {
	ctx := context.Background()
	clk := clock.System{}
	var ruleStore rules.RuleRepository // your rule store, as above

	traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
	if !traps.Exists() {
		set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
		if err != nil {
			log.Fatal(err)
		}
		if err := traps.Write(set); err != nil {
			log.Fatal(err)
		}
	}
	// The paths your build puts in your scripts.
	if set := traps.Load(); set != nil {
		for _, trap := range set.Traps() {
			fmt.Println(trap.Path)
		}
	}

	day := int64(86400) // nil bans for good
	trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(checks.NewRuleListRule(ruleStore, clk, nil), trapRule)
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
	_, _ = firewall, ctx
}

// Example_scannerProbes denies the paths scanners try and bans a client
// that keeps trying (docs/guide/scanner-probes.md).
func Example_scannerProbes() {
	clk := clock.System{}
	var ruleStore rules.RuleRepository // your rule store
	var db *sqlstore.Database          // your database
	counters := sqlstore.NewCounterStore(db, clk)

	groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
		probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
	catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"})
	if err != nil {
		log.Fatal(err)
	}
	routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"})
	if err != nil {
		log.Fatal(err)
	}
	config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
	config.Routes = routes
	probeRule, err := checks.NewProbeRule(catalogue, config)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(checks.NewRuleListRule(ruleStore, clk, nil), probeRule)
	// The counter store counts the probes before the ban, an IPv6 client by its /64.
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
	_ = firewall
}

// Example_alerts sends ban alerts to Slack, Discord and Telegram, throttled
// and after the response (docs/guide/alerts.md).
func Example_alerts() {
	clk := clock.System{}
	var ruleStore rules.RuleRepository  // your rule store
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
}

// Example_edgeSync pushes the permanent bans to a Cloudflare IP list, from
// cron (docs/guide/edge-firewalls.md).
func Example_edgeSync() {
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
}

// Example_settings changes settings at run time and reads them back
// (docs/guide/configuration.md).
func Example_settings() {
	ctx := context.Background()
	var db *sqlstore.Database // your database
	store := sqlstore.NewSettingsRepository(db)
	schema := settings.DefaultSchema()
	static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

	box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
	if err != nil {
		log.Fatal(err)
	}
	update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
	current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
	if err != nil {
		log.Fatal(err) // an *settings.InvalidSettingError names the setting
	}
	perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(*perMinute)
}

// Example_prune is the scheduled clean-up of docs/guide/without-middleware.md.
func Example_prune() {
	ctx := context.Background()
	clk := clock.System{}
	var db *sqlstore.Database // your database
	ruleStore, logStore, counters := sqlstore.NewRuleRepository(db, clk), sqlstore.NewLogRepository(db), sqlstore.NewCounterStore(db, clk)
	var dispatcher *dispatch.EventDispatcher

	retention := 30 // days of logs to keep; nil keeps them all
	pruned, err := actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &retention)
	if err != nil {
		log.Print(err)
	}
	if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
		log.Print(err)
	}
	_ = pruned // the counts, also dispatched as events.ExpiredPruned
}

// Example_forEdge reads the client behind Cloudflare and a load balancer
// of your own (docs/guide/middleware.md).
func Example_forEdge() {
	visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
	if err != nil {
		log.Fatal(err)
	}
	ranges := httpx.LoadEdgeRanges(enums.TrustedEdgeCloudflare, "/var/lib/myapp/edge-ranges")
	fresher, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, &ranges, nil)
	if err != nil {
		log.Fatal(err)
	}
	_, _ = visitors, fresher
}
