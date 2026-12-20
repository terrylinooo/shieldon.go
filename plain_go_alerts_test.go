package shieldon_test

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// The alerts wired without a framework, as PHP PlainPhpAlertsTest wires
// those of docs/3.x/without-laravel.md: only the HTTP client, the stores
// and the clock differ. PHP keeps the rules and counters in SQLite through
// PDO; the module's SQLite driver is test-only (storage/sqlstore), so the
// in-memory stores stand in, which run the same store suites.
type plainAlerts struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	http     *fakes.HTTPClient
	alerts   *alerts.SendBanAlerts
	events   *dispatch.EventDispatcher
	firewall *shieldon.Firewall
}

func newPlainAlerts(t *testing.T) *plainAlerts {
	t.Helper()
	p := &plainAlerts{clock: clock.NewFrozenAt(1_700_000_400), http: fakes.NewHTTPClient()}
	p.rules = storage.NewInMemoryRuleRepository(p.clock)
	counters := storage.NewInMemoryCounterStore(p.clock)
	webhooks := alerts.NewHTTPWebhookPoster(p.http)

	throttleConfig := alerts.DefaultThrottleConfig()
	throttleConfig.Window = 600
	throttle, err := alerts.NewThrottle(counters, p.clock, throttleConfig)
	if err != nil {
		t.Fatal(err)
	}
	composer, err := alerts.NewComposer(alerts.ComposerConfig{Site: "example.com", TimeZone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	p.alerts, err = alerts.Throttled(
		alerts.FromSettings(webhooks, map[string]string{
			"slack_webhook_url":   "",
			"discord_webhook_url": "",
			"telegram_bot_token":  "123456:ABC-DEF",
			"telegram_chat_id":    "-1001234567890",
		}, nil, nil),
		throttle,
		alerts.BanAlertsConfig{Writer: composer, Kinds: []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindManualBan}},
	)
	if err != nil {
		t.Fatal(err)
	}
	p.events = dispatch.New(p.alerts.Listeners()...)

	perSecond := 2
	frequencyConfig := filters.DefaultFrequencyConfig()
	frequencyConfig.PerSecond = &perSecond
	frequency, err := filters.NewFrequencyFilter(counters, p.clock, frequencyConfig)
	if err != nil {
		t.Fatal(err)
	}
	p.firewall = shieldon.NewFirewall(
		inspection.NewInspectionPipeline(checks.NewRuleListRule(p.rules, p.clock, nil), frequency),
		shieldon.WithEvents(p.events),
		shieldon.WithTemporaryBans(temporaryBans(t, p.rules, p.clock, 3600)),
		shieldon.WithClock(p.clock),
	)
	return p
}

// banIP stores a manual ban and announces it, as PHP's BanIp action does.
// The actions are not ported yet; this is BanIp's __invoke without a
// duration.
func (p *plainAlerts) banIP(t *testing.T, ip string) {
	t.Helper()
	ctx := t.Context()
	rule, err := rules.Deny(ip, enums.ReasonManualBan, p.clock.Now(), time.Time{})
	if err == nil {
		err = p.rules.Save(ctx, rule)
	}
	if err == nil {
		err = p.events.Dispatch(ctx, &events.IPBanned{Rule: rule, Manual: true})
	}
	if err != nil {
		t.Fatal(err)
	}
}

// bannedTexts returns the first line of each message posted.
func bannedTexts(t *testing.T, http *fakes.HTTPClient) []string {
	t.Helper()
	texts := []string{}
	for _, body := range http.Bodies {
		var message struct{ Text string }
		if err := json.Unmarshal(body, &message); err != nil {
			t.Fatal(err)
		}
		first, _, _ := strings.Cut(message.Text, "\n")
		texts = append(texts, first)
	}
	return texts
}

// PHP PlainPhpAlertsTest: "alerts once per window about the bans the firewall stores, then sums up the rest"
func TestPlainAlertsOncePerWindowAboutTheBansTheFirewallStoresThenSumsUpTheRest(t *testing.T) {
	p := newPlainAlerts(t)
	factory, err := httpx.NewVisitorFactory(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		request := httptest.NewRequest("GET", "/", nil)
		request.RemoteAddr = ip + ":51234"
		v, err := factory.FromRequest(request, "")
		if err != nil {
			t.Fatal(err)
		}
		for range 3 {
			inspect(t, p.firewall, v)
		}
	}

	p.banIP(t, "198.51.100.7")

	p.clock.Advance(600 * time.Second)
	p.alerts.Flush(t.Context())

	want := []string{
		"example.com: 192.0.2.1 is banned for a while",
		"example.com: 198.51.100.7 was banned by an administrator",
		"example.com: 2 more temporary bans during this period",
	}
	if got := bannedTexts(t, p.http); !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}
	if got := p.http.Requests[0].URL.String(); got != "https://api.telegram.org/bot123456:ABC-DEF/sendMessage" {
		t.Error(got)
	}
}
