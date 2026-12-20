package actions_test

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

type banFixture struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	events   *fakes.RecordingDispatcher
	ban      *actions.BanIP
	unban    *actions.UnbanIP
	firewall *shieldon.Firewall
}

func newBanFixture() *banFixture {
	f := &banFixture{clock: clock.NewFrozenAt(1_728_000_000), events: &fakes.RecordingDispatcher{}}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	f.ban = actions.NewBanIP(f.rules, f.clock, f.events)
	f.unban = actions.NewUnbanIP(f.rules, f.events)
	f.firewall = shieldon.NewFirewall(inspection.NewInspectionPipeline(checks.NewRuleListRule(f.rules, f.clock, nil)), shieldon.WithClock(f.clock))
	return f
}

// PHP BanIpTest: "bans an address for good, so the firewall refuses it"
func TestBansAnAddressForGoodSoTheFirewallRefusesIt(t *testing.T) {
	f := newBanFixture()
	rule := must(f.ban.Ban(t.Context(), "2001:DB8::1"))

	if rule.IP() != "2001:db8::1" || rule.Type() != enums.RuleTypeDeny || rule.Reason() != enums.ReasonManualBan || !rule.ExpiresAt().IsZero() {
		t.Errorf("rule = %+v", rule)
	}
	if got := find(t, f.rules, "2001:db8::1"); got == nil || !reflect.DeepEqual(*got, rule) {
		t.Errorf("stored = %+v", got)
	}
	if got := action(t, f.firewall, visitor(t, "2001:db8::1", "")); got != enums.ActionDeny {
		t.Errorf("action = %s", got)
	}
	if want := []any{&events.IPBanned{Rule: rule, Manual: true}}; !reflect.DeepEqual(f.events.Events, want) {
		t.Errorf("events = %#v", f.events.Events)
	}
}

// PHP BanIpTest: "bans an address for a while"
func TestBansAnAddressForAWhile(t *testing.T) {
	f := newBanFixture()
	rule := must(f.ban.BanFor(t.Context(), "192.0.2.1", 600))
	if !rule.ExpiresAt().Equal(f.clock.Now().Add(600 * time.Second)) {
		t.Errorf("expires at %v", rule.ExpiresAt())
	}
	f.clock.Advance(600 * time.Second)
	if got := action(t, f.firewall, visitor(t, "192.0.2.1", "")); got != enums.ActionAllow {
		t.Errorf("action = %s", got)
	}
}

// PHP BanIpTest: "replaces an allow rule"
func TestBanReplacesAnAllowRule(t *testing.T) {
	f := newBanFixture()
	r, err := rules.Allow("192.0.2.1", f.clock.Now(), time.Time{})
	save(t, f.rules, r, err)
	must(f.ban.Ban(t.Context(), "192.0.2.1"))
	if got := find(t, f.rules, "192.0.2.1"); got.Type() != enums.RuleTypeDeny {
		t.Errorf("type = %s", got.Type())
	}
}

// PHP BanIpTest: "refuses an invalid address or length"
func TestBanRefusesAnInvalidAddressOrLength(t *testing.T) {
	f := newBanFixture()
	cases := []struct {
		ip      string
		seconds int64
	}{
		{"not-an-ip", 0}, {"192.0.2.0/24", 0},
		{"192.0.2.1", -1}, {"192.0.2.1", actions.MaxSeconds + 1}, {"192.0.2.1", math.MaxInt64},
	}
	for _, c := range cases {
		var err error
		if c.seconds == 0 {
			_, err = f.ban.Ban(t.Context(), c.ip)
		} else {
			_, err = f.ban.BanFor(t.Context(), c.ip, c.seconds)
		}
		if !errors.Is(err, actions.ErrInvalidArgument) {
			t.Errorf("%s %d: %v", c.ip, c.seconds, err)
		}
	}
	if _, err := f.ban.BanFor(t.Context(), "192.0.2.1", 0); err == nil {
		t.Error("0 seconds accepted")
	}
	if !errors.Is(errOf(f.ban.Ban(t.Context(), "nope")), rules.ErrInvalidArgument) {
		t.Error("the rule's error is not wrapped")
	}
}

func errOf[T any](_ T, err error) error { return err }

// PHP BanIpTest: "lifts a manual or automatic ban"
func TestLiftsAManualOrAutomaticBan(t *testing.T) {
	for _, kind := range []string{"temporary", "permanent"} {
		t.Run(kind, func(t *testing.T) {
			f := newBanFixture()
			now := f.clock.Now()
			var ban rules.Rule
			if kind == "temporary" {
				r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, now, now.Add(time.Minute))
				ban = save(t, f.rules, r, err)
			} else {
				r, err := rules.Deny("192.0.2.1", enums.ReasonManualBan, now, time.Time{})
				ban = save(t, f.rules, r, err)
			}
			lifted, ok, err := f.unban.Unban(t.Context(), "192.0.2.1")
			if err != nil || !ok || !reflect.DeepEqual(lifted, ban) {
				t.Fatalf("Unban = %+v, %v, %v", lifted, ok, err)
			}
			if find(t, f.rules, "192.0.2.1") != nil {
				t.Error("still stored")
			}
			if got := action(t, f.firewall, visitor(t, "192.0.2.1", "")); got != enums.ActionAllow {
				t.Errorf("action = %s", got)
			}
			if want := []any{&events.IPUnbanned{Rule: ban}}; !reflect.DeepEqual(f.events.Events, want) {
				t.Errorf("events = %#v", f.events.Events)
			}
		})
	}
}

// PHP BanIpTest: "leaves an allow rule and an address without a ban alone"
func TestUnbanLeavesAnAllowRuleAndAnAddressWithoutABanAlone(t *testing.T) {
	f := newBanFixture()
	r, err := rules.Allow("192.0.2.1", f.clock.Now(), time.Time{})
	allow := save(t, f.rules, r, err)
	for _, ip := range []string{"192.0.2.1", "192.0.2.2"} {
		if _, ok, err := f.unban.Unban(t.Context(), ip); ok || err != nil {
			t.Errorf("%s: %v, %v", ip, ok, err)
		}
	}
	if got := find(t, f.rules, "192.0.2.1"); !reflect.DeepEqual(*got, allow) || len(f.events.Events) != 0 {
		t.Errorf("stored %+v, events %v", got, f.events.Events)
	}
}

// PHP BanIpTest: "finds the ban under any spelling of the address"
func TestFindsTheBanUnderAnySpellingOfTheAddress(t *testing.T) {
	f := newBanFixture()
	must(f.ban.Ban(t.Context(), "2001:db8::1"))
	if _, ok, err := f.unban.Unban(t.Context(), "2001:0DB8:0:0::1"); !ok || err != nil {
		t.Errorf("Unban = %v, %v", ok, err)
	}
}

// PHP BanIpTest: "refuses an invalid address to unban"
func TestRefusesAnInvalidAddressToUnban(t *testing.T) {
	_, _, err := newBanFixture().unban.Unban(t.Context(), "nope")
	if !errors.Is(err, actions.ErrInvalidArgument) || err.Error() != `"nope" is not a valid IP address.` {
		t.Errorf("err = %v", err)
	}
}

// tickingClock moves a second on every read, as a real clock can between
// two reads that straddle a second boundary.
type tickingClock struct{ now int64 }

func (c *tickingClock) Now() time.Time {
	c.now++
	return clock.At(c.now)
}

// Go only (review): the clock is read once, so a timed ban or allow lasts
// exactly what was asked, as PHP's single $now gives.
func TestBanAndAllowReadTheClockOnceForTheCreationAndTheExpiry(t *testing.T) {
	ticking := &tickingClock{now: 1_728_000_000}
	repo := storage.NewInMemoryRuleRepository(clock.NewFrozenAt(1_728_000_000))
	banned, err := actions.NewBanIP(repo, ticking, nil).BanFor(t.Context(), "192.0.2.1", 3600)
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := actions.NewAllowIP(repo, ticking, nil).AllowFor(t.Context(), "192.0.2.2", 3600)
	if err != nil {
		t.Fatal(err)
	}
	for name, rule := range map[string]rules.Rule{"ban": banned, "allow": allowed} {
		if got := rule.ExpiresAt().Sub(rule.CreatedAt()); got != time.Hour {
			t.Errorf("%s lasts %s, want 1h", name, got)
		}
	}
}
