package actions_test

import (
	"errors"
	"reflect"
	"strings"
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

type allowFixture struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	events   *fakes.RecordingDispatcher
	allow    *actions.AllowIP
	revoke   *actions.RevokeAllow
	firewall *shieldon.Firewall
}

func newAllowFixture(t *testing.T) *allowFixture {
	f := &allowFixture{clock: clock.NewFrozenAt(1_728_000_000), events: &fakes.RecordingDispatcher{}}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	f.allow = actions.NewAllowIP(f.rules, f.clock, f.events)
	f.revoke = actions.NewRevokeAllow(f.rules, f.events)
	denyAll := must(checks.NewIPRule(nil, nil, true))
	f.firewall = shieldon.NewFirewall(inspection.NewInspectionPipeline(checks.NewRuleListRule(f.rules, f.clock, nil), denyAll), shieldon.WithClock(f.clock))
	return f
}

// PHP AllowIpTest: "allows an address for good, so it skips the later stages"
func TestAllowsAnAddressForGoodSoItSkipsTheLaterStages(t *testing.T) {
	f := newAllowFixture(t)
	if got := action(t, f.firewall, visitor(t, "2001:db8::1", "")); got != enums.ActionDeny {
		t.Fatalf("before: %s", got)
	}
	rule := must(f.allow.Allow(t.Context(), "2001:DB8::1"))
	if rule.IP() != "2001:db8::1" || rule.Type() != enums.RuleTypeAllow || rule.Reason() != enums.ReasonIPAllowed || !rule.ExpiresAt().IsZero() {
		t.Errorf("rule = %+v", rule)
	}
	if got := find(t, f.rules, "2001:db8::1"); !reflect.DeepEqual(*got, rule) {
		t.Errorf("stored = %+v", got)
	}
	if got := action(t, f.firewall, visitor(t, "2001:db8::1", "")); got != enums.ActionAllow {
		t.Errorf("after: %s", got)
	}
	if want := []any{&events.IPAllowed{Rule: rule}}; !reflect.DeepEqual(f.events.Events, want) {
		t.Errorf("events = %#v", f.events.Events)
	}
}

// PHP AllowIpTest: "allows an address for a while"
func TestAllowsAnAddressForAWhile(t *testing.T) {
	f := newAllowFixture(t)
	rule := must(f.allow.AllowFor(t.Context(), "192.0.2.1", 600))
	if !rule.ExpiresAt().Equal(f.clock.Now().Add(600 * time.Second)) {
		t.Errorf("expires at %v", rule.ExpiresAt())
	}
	f.clock.Advance(600 * time.Second)
	if got := action(t, f.firewall, visitor(t, "192.0.2.1", "")); got != enums.ActionDeny {
		t.Errorf("action = %s", got)
	}
}

// PHP AllowIpTest: "replaces a ban"
func TestAllowReplacesABan(t *testing.T) {
	f := newAllowFixture(t)
	r, err := rules.Deny("192.0.2.1", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	save(t, f.rules, r, err)
	must(f.allow.Allow(t.Context(), "192.0.2.1"))
	if got := find(t, f.rules, "192.0.2.1"); got.Type() != enums.RuleTypeAllow {
		t.Errorf("type = %s", got.Type())
	}
}

// PHP AllowIpTest: "refuses a bad address or length without storing anything"
func TestAllowRefusesABadAddressOrLengthWithoutStoringAnything(t *testing.T) {
	cases := []struct {
		ip      string
		seconds int64
		message string
	}{
		{"example.com", 0, `"example.com" is not a valid IP address.`},
		{"192.0.2.1", -5, "An allow must last between 1 and 3153600000 seconds"},
		{"192.0.2.1", actions.MaxSeconds + 1, "leave the duration out for a permanent allow"},
	}
	for _, c := range cases {
		f := newAllowFixture(t)
		var err error
		if c.seconds == 0 {
			_, err = f.allow.Allow(t.Context(), c.ip)
		} else {
			_, err = f.allow.AllowFor(t.Context(), c.ip, c.seconds)
		}
		if !errors.Is(err, actions.ErrInvalidArgument) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", c.ip, err)
		}
		if n := must(f.rules.Count(t.Context(), "")); n != 0 || len(f.events.Events) != 0 {
			t.Errorf("stored %d, events %v", n, f.events.Events)
		}
	}
}

// PHP AllowIpTest: "revokes an allow, so the address is inspected again"
func TestRevokesAnAllowSoTheAddressIsInspectedAgain(t *testing.T) {
	f := newAllowFixture(t)
	rule := must(f.allow.Allow(t.Context(), "192.0.2.1"))
	f.events.Events = nil
	revoked, ok, err := f.revoke.Revoke(t.Context(), "192.0.2.1")
	if !ok || err != nil || !reflect.DeepEqual(revoked, rule) {
		t.Fatalf("Revoke = %+v, %v, %v", revoked, ok, err)
	}
	if find(t, f.rules, "192.0.2.1") != nil {
		t.Error("still stored")
	}
	if got := action(t, f.firewall, visitor(t, "192.0.2.1", "")); got != enums.ActionDeny {
		t.Errorf("action = %s", got)
	}
	if want := []any{&events.AllowRevoked{Rule: rule}}; !reflect.DeepEqual(f.events.Events, want) {
		t.Errorf("events = %#v", f.events.Events)
	}
}

// PHP AllowIpTest: "leaves a ban alone and reports that there was no allow"
func TestRevokeLeavesABanAloneAndReportsThatThereWasNoAllow(t *testing.T) {
	f := newAllowFixture(t)
	r, err := rules.Deny("192.0.2.1", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	ban := save(t, f.rules, r, err)
	for _, ip := range []string{"192.0.2.1", "192.0.2.2"} {
		if _, ok, err := f.revoke.Revoke(t.Context(), ip); ok || err != nil {
			t.Errorf("%s: %v, %v", ip, ok, err)
		}
	}
	if got := find(t, f.rules, "192.0.2.1"); !reflect.DeepEqual(*got, ban) || len(f.events.Events) != 0 {
		t.Errorf("stored %+v, events %v", got, f.events.Events)
	}
}

// PHP AllowIpTest: "refuses to revoke for a bad address"
func TestRefusesToRevokeForABadAddress(t *testing.T) {
	_, _, err := newAllowFixture(t).revoke.Revoke(t.Context(), "nope")
	if !errors.Is(err, actions.ErrInvalidArgument) || err.Error() != `"nope" is not a valid IP address.` {
		t.Errorf("err = %v", err)
	}
}
