package shieldon_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// The "through the firewall" cases of PHP RequestedBansTest: an allow list
// for 198.51.100.0/24, the stored rules, and a honeypot banning for an
// hour, with the default crawlers.
type throughFirewall struct {
	events *fakes.RecordingDispatcher
	rules  *storage.InMemoryRuleRepository
	clock  *clock.Frozen
	bans   *rules.RequestedBans
	traps  *honeypot.TrapSet
}

const trapPath = "/checkout/paypal/capture/b81d04f6a2"

func newThroughFirewall(t *testing.T) *throughFirewall {
	t.Helper()
	c := clock.NewFrozenAt(1_700_000_000)
	r := storage.NewInMemoryRuleRepository(c)
	trap, err := honeypot.NewTrap(trapPath, "paypal", "checkoutPaypalCapture")
	if err != nil {
		t.Fatal(err)
	}
	traps, err := honeypot.NewTrapSet([]honeypot.Trap{trap}, time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return &throughFirewall{events: &fakes.RecordingDispatcher{}, rules: r, clock: c, bans: rules.NewRequestedBans(r, c, nil, 64), traps: traps}
}

func (f *throughFirewall) firewall(t *testing.T, bans *rules.RequestedBans) *shieldon.Firewall {
	t.Helper()
	ip, err := checks.NewIPRule([]string{"198.51.100.0/24"}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	hour := int64(3600)
	trap, err := checks.NewHoneypotRule(f.traps, checks.HoneypotConfig{BanSeconds: &hour, Crawlers: checks.DefaultTrustedBots()})
	if err != nil {
		t.Fatal(err)
	}
	opts := []shieldon.Option{shieldon.WithEvents(f.events), shieldon.WithClock(f.clock)}
	if bans != nil {
		opts = append(opts, shieldon.WithRequestedBans(bans))
	}
	return shieldon.NewFirewall(inspection.NewInspectionPipeline(ip, checks.NewRuleListRule(f.rules, f.clock, nil), trap), opts...)
}

func (f *throughFirewall) trap(t *testing.T, ip, userAgent string) *inspection.Visitor {
	t.Helper()
	if userAgent == "" {
		userAgent = "curl/8.5"
	}
	return visitor(t, inspection.VisitorParams{IP: ip, UserAgent: userAgent, Path: trapPath})
}

func (f *throughFirewall) find(t *testing.T, ip string) *rules.Rule {
	t.Helper()
	rule, err := f.rules.Find(context.Background(), ip)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func (f *throughFirewall) count(t *testing.T) int {
	t.Helper()
	n, err := f.rules.Count(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func eventTypes(list []any) []string {
	var out []string
	for _, e := range list {
		out = append(out, reflect.TypeOf(e).Elem().Name())
	}
	return out
}

// PHP RequestedBansTest: "through the firewall" / "bans a client that requests a trap, announces it and denies it from then on"
func TestRequestedBansThroughTheFirewallBansAClientThatRequestsATrap(t *testing.T) {
	f := newThroughFirewall(t)
	firewall := f.firewall(t, f.bans)
	verdict := inspect(t, firewall, f.trap(t, "203.0.113.7", ""))
	if verdict.Action() != enums.ActionDeny || verdict.Reason() != enums.ReasonHoneypot ||
		!reflect.DeepEqual(verdict.VisibleContext(), map[string]any{"retry_after": 3600}) {
		t.Fatal(verdict.Action(), verdict.VisibleContext())
	}
	if rule := f.find(t, "203.0.113.7"); rule == nil || rule.Reason() != enums.ReasonHoneypot {
		t.Fatal(rule)
	}
	if got := eventTypes(f.events.Events); !reflect.DeepEqual(got, []string{"IPBanned", "VisitorBlocked"}) {
		t.Fatal(got)
	}
	if f.events.Events[0].(*events.IPBanned).Manual {
		t.Fatal("manual")
	}
	if kind, ok := alerts.KindOf(f.events.Events[0]); !ok || kind != enums.AlertKindHoneypotBan {
		t.Fatal(kind, ok)
	}

	// Any page now: the stored ban denies it, and stores nothing more.
	f.clock.Advance(60 * time.Second)
	next := inspect(t, firewall, visitor(t, inspection.VisitorParams{IP: "203.0.113.7", Path: "/"}))
	if next.Action() != enums.ActionDeny || next.Reason() != enums.ReasonHoneypot ||
		!reflect.DeepEqual(next.VisibleContext(), map[string]any{"retry_after": 3540}) {
		t.Fatal(next.Action(), next.VisibleContext())
	}
	if got := eventTypes(f.events.Events); !reflect.DeepEqual(got, []string{"IPBanned", "VisitorBlocked", "VisitorBlocked"}) {
		t.Fatal(got)
	}
}

// PHP RequestedBansTest: "through the firewall" / "lets an allowed address through a trap, banning nothing"
func TestRequestedBansThroughTheFirewallLetsAnAllowedAddressThroughATrap(t *testing.T) {
	f := newThroughFirewall(t)
	firewall := f.firewall(t, f.bans)
	allow, _ := rules.Allow("203.0.113.8", f.clock.Now(), time.Time{})
	if err := f.rules.Save(context.Background(), allow); err != nil {
		t.Fatal(err)
	}
	if !inspect(t, firewall, f.trap(t, "198.51.100.20", "")).IsAllowed() || !inspect(t, firewall, f.trap(t, "203.0.113.8", "")).IsAllowed() {
		t.Fatal("not allowed")
	}
	if f.count(t) != 1 || len(f.events.Events) != 0 {
		t.Fatal(f.count(t), f.events.Events)
	}
}

// PHP RequestedBansTest: "through the firewall" / "bans a claimed crawler on a trap for 10 minutes"
func TestRequestedBansThroughTheFirewallBansAClaimedCrawlerForTenMinutes(t *testing.T) {
	f := newThroughFirewall(t)
	verdict := inspect(t, f.firewall(t, f.bans), f.trap(t, "66.249.66.1", "Mozilla/5.0 (compatible; Googlebot/2.1)"))
	if verdict.Action() != enums.ActionDeny || !reflect.DeepEqual(verdict.VisibleContext(), map[string]any{"retry_after": 600}) {
		t.Fatal(verdict.Action(), verdict.VisibleContext())
	}
	if rule := f.find(t, "66.249.66.1"); rule == nil || rule.ExpiresAt().Unix() != 1_700_000_600 {
		t.Fatal(rule)
	}
}

// PHP RequestedBansTest: "through the firewall" / "denies an image another site embeds without banning its visitor"
func TestRequestedBansThroughTheFirewallDeniesACrossSiteImageWithoutBanning(t *testing.T) {
	f := newThroughFirewall(t)
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7", UserAgent: "Mozilla/5.0", Path: trapPath,
		Headers: map[string]string{"sec-fetch-site": "cross-site", "sec-fetch-dest": "image"}})
	if inspect(t, f.firewall(t, f.bans), v).Action() != enums.ActionDeny || f.count(t) != 0 {
		t.Fatal("banned")
	}
	if got := eventTypes(f.events.Events); !reflect.DeepEqual(got, []string{"VisitorBlocked"}) {
		t.Fatal(got)
	}
}

// PHP RequestedBansTest: "through the firewall" / "challenges a visitor with a temporary ban on a trap, as its stored rule says, without a new ban"
func TestRequestedBansThroughTheFirewallChallengesAVisitorWithATemporaryBan(t *testing.T) {
	// The stored rules run first: the visitor sees the CAPTCHA, and the trap does not escalate it.
	f := newThroughFirewall(t)
	firewall := f.firewall(t, f.bans)
	now := f.clock.Now()
	ban, _ := rules.TemporaryDeny("203.0.113.9", enums.ReasonMinutelyLimit, now, now.Add(600*time.Second))
	if err := f.rules.Save(context.Background(), ban); err != nil {
		t.Fatal(err)
	}
	if got := inspect(t, firewall, f.trap(t, "203.0.113.9", "")); got.Action() != enums.ActionChallenge {
		t.Fatal(got.Action())
	}
	if rule := f.find(t, "203.0.113.9"); rule == nil || rule.Type() != enums.RuleTypeTemporaryDeny {
		t.Fatal(rule)
	}
}

// PHP RequestedBansTest: "through the firewall" / "only denies without RequestedBans"
func TestRequestedBansThroughTheFirewallOnlyDeniesWithoutRequestedBans(t *testing.T) {
	f := newThroughFirewall(t)
	verdict := inspect(t, f.firewall(t, nil), f.trap(t, "203.0.113.7", ""))
	if verdict.Action() != enums.ActionDeny || len(verdict.VisibleContext()) != 0 || f.count(t) != 0 {
		t.Fatal(verdict.Action(), verdict.VisibleContext())
	}
}
