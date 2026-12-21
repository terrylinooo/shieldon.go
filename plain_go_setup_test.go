package shieldon_test

import (
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes/fakecaptcha"
	"github.com/terrylinooo/shieldon.go/storage"
)

// The firewall wired by hand, as docs/guide/without-middleware.md shows it (PHP
// PlainPhpSetupTest runs the front controller of
// docs/3.x/without-laravel.md): only the stores and the clock differ. PHP
// keeps the rules and counters in SQLite through PDO; the module's SQLite
// driver is test-only (storage/sqlstore), so the in-memory stores stand
// in, which run the same store suites.
type plainSetup struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	pipeline *inspection.InspectionPipeline
	firewall *shieldon.Firewall
	factory  *httpx.VisitorFactory
}

func newPlainSetup(t *testing.T) *plainSetup {
	t.Helper()
	p := &plainSetup{clock: clock.NewFrozenAt(1_700_000_000)}
	p.rules = storage.NewInMemoryRuleRepository(p.clock)
	counters := storage.NewInMemoryCounterStore(p.clock)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		t.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	config := filters.DefaultFrequencyConfig()
	config.PerSecond, config.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, p.clock, config)
	if err != nil {
		t.Fatal(err)
	}
	p.pipeline = inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(p.rules, p.clock, nil), userAgents, frequency)
	p.firewall = shieldon.NewFirewall(p.pipeline,
		shieldon.WithTemporaryBans(temporaryBans(t, p.rules, p.clock, 3600)),
		shieldon.WithClock(p.clock),
	)
	if p.factory, err = httpx.NewVisitorFactory(nil); err != nil {
		t.Fatal(err)
	}
	return p
}

// visitor builds the visitor of a GET / from remote with a user agent.
func (p *plainSetup) visitor(t *testing.T, remote, userAgent string) *inspection.Visitor {
	t.Helper()
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = remote + ":51234"
	request.Header.Del("User-Agent")
	if userAgent != "" {
		request.Header.Set("User-Agent", userAgent)
	}
	v, err := p.factory.FromRequest(request, "")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// PHP PlainPhpSetupTest: "lets a visitor through until a limit trips, then keeps them challenged"
func TestPlainSetupLetsAVisitorThroughUntilALimitTripsThenKeepsThemChallenged(t *testing.T) {
	p := newPlainSetup(t)
	v := p.visitor(t, "192.0.2.10", "Mozilla/5.0")
	for range 5 {
		if !inspect(t, p.firewall, v).IsAllowed() {
			t.Fatal("refused under the limit")
		}
	}
	verdict := inspect(t, p.firewall, v)
	if verdict.Action() != enums.ActionChallenge || !reflect.DeepEqual(verdict.VisibleContext(), map[string]any{"retry_after": 3600}) {
		t.Errorf("verdict = %s %v", verdict.Action(), verdict.VisibleContext())
	}
	if rule, _ := p.rules.Find(t.Context(), "192.0.2.10"); rule == nil || rule.Type() != enums.RuleTypeTemporaryDeny {
		t.Errorf("rule = %+v", rule)
	}
	// A minute later the filter window is over, but the ban is not.
	p.clock.Advance(time.Minute)
	if got := inspect(t, p.firewall, v).Action(); got != enums.ActionChallenge {
		t.Errorf("a minute later: %s", got)
	}
}

// PHP PlainPhpSetupTest: "lets the visitor back in once they solve the challenge"
func TestPlainSetupLetsTheVisitorBackInOnceTheySolveTheChallenge(t *testing.T) {
	p := newPlainSetup(t)
	v := p.visitor(t, "192.0.2.10", "Mozilla/5.0")
	for range 6 {
		inspect(t, p.firewall, v)
	}
	outcome, err := actions.NewResolveChallenge(p.rules, p.pipeline, nil, nil).Resolve(t.Context(), v, &fakecaptcha.Captcha{}, url.Values{"answer": {"human"}})
	if err != nil || outcome != enums.ChallengeOutcomePassed {
		t.Fatalf("outcome = %s, %v", outcome, err)
	}
	if !inspect(t, p.firewall, v).IsAllowed() {
		t.Error("still refused")
	}
}

// PHP PlainPhpSetupTest: "denies a listed crawler and never challenges the allowed address"
func TestPlainSetupDeniesAListedCrawlerAndNeverChallengesTheAllowedAddress(t *testing.T) {
	p := newPlainSetup(t)
	crawler := p.visitor(t, "192.0.2.11", "Mozilla/5.0 (compatible; AhrefsBot/7.0)")
	local := p.visitor(t, "127.0.0.1", "")
	if got := inspect(t, p.firewall, crawler).Action(); got != enums.ActionDeny {
		t.Errorf("crawler: %s", got)
	}
	for range 10 {
		if !inspect(t, p.firewall, local).IsAllowed() {
			t.Fatal("the allowed address was refused")
		}
	}
}
