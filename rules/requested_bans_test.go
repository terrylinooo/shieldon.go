package rules_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

type requestedFixture struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	bans     *rules.RequestedBans
	visitor  *inspection.Visitor
	counters *storage.InMemoryCounterStore
	verdict  *inspection.Verdict
}

func newRequestedFixture(t *testing.T) *requestedFixture {
	f := &requestedFixture{clock: clock.NewFrozenAt(1_700_000_000)}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	f.bans = rules.NewRequestedBans(f.rules, f.clock, nil, 64)
	f.visitor = visitor(t, "192.0.2.1")
	return f
}

// newWaitingFixture is the fixture of "a ban that waits for several
// requests": a counter store, and a deny asking for a ban of an hour at the
// third probe within 600 seconds.
func newWaitingFixture(t *testing.T) *requestedFixture {
	f := newRequestedFixture(t)
	f.counters = storage.NewInMemoryCounterStore(f.clock)
	f.bans = rules.NewRequestedBans(f.rules, f.clock, f.counters, 64)
	f.verdict = inspection.Deny(enums.ReasonScanProbe, "/.env", nil, waiting(t, 3600, 3, 600))
	return f
}

func waiting(t *testing.T, seconds int64, after, within int) *inspection.BanRequest {
	t.Helper()
	ban, err := banFor(t, seconds).WaitingFor(after, within)
	if err != nil {
		t.Fatal(err)
	}
	return &ban
}

func (f *requestedFixture) ban(t *testing.T, v *inspection.Visitor, verdict *inspection.Verdict) *rules.Rule {
	t.Helper()
	ban, err := f.bans.Ban(context.Background(), v, verdict)
	if err != nil {
		t.Fatal(err)
	}
	return ban
}

func (f *requestedFixture) counter(t *testing.T, key string) int {
	t.Helper()
	n, err := f.counters.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// PHP RequestedBansTest: "bans a visitor for as long as the verdict asks"
func TestRequestedBansBansAVisitorForAsLongAsTheVerdictAsks(t *testing.T) {
	f := newRequestedFixture(t)
	verdict := inspection.Deny(enums.ReasonHoneypot, "/a/b", map[string]any{"limit": 3}, banFor(t, 600))
	ban := f.ban(t, f.visitor, verdict)
	want, _ := rules.Deny("192.0.2.1", enums.ReasonHoneypot, f.clock.Now(), plus(f.clock.Now(), 600))
	if ban == nil || !reflect.DeepEqual(*ban, want) {
		t.Fatalf("%+v", ban)
	}
	if got := find(t, f.rules, "192.0.2.1"); !reflect.DeepEqual(got, ban) {
		t.Fatalf("%+v", got)
	}
	announced := f.bans.Announce(verdict, *ban)
	if !reflect.DeepEqual(announced.Context(), map[string]any{"retry_after": 600, "limit": 3}) || !reflect.DeepEqual(announced.Ban(), verdict.Ban()) {
		t.Fatalf("%v", announced.Context())
	}
}

// PHP RequestedBansTest: "bans for good when the verdict asks for no time"
func TestRequestedBansBansForGoodWhenTheVerdictAsksForNoTime(t *testing.T) {
	f := newRequestedFixture(t)
	ban := f.ban(t, f.visitor, inspection.Deny(enums.ReasonHoneypot, "", nil, forGood()))
	if ban == nil || ban.Type() != enums.RuleTypeDeny || !ban.ExpiresAt().IsZero() {
		t.Fatalf("%+v", ban)
	}
	// No retry_after for a ban that never ends.
	if got := f.bans.Announce(inspection.Deny(enums.ReasonHoneypot, "", nil, nil), *ban).Context(); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

// PHP RequestedBansTest: "bans for a hundred years at most"
func TestRequestedBansBansForAHundredYearsAtMost(t *testing.T) {
	f := newRequestedFixture(t)
	ban := f.ban(t, f.visitor, inspection.Deny(enums.ReasonHoneypot, "", nil, banFor(t, inspection.MaxBanSeconds)))
	if ban == nil || ban.ExpiresAt().Unix() != 1_700_000_000+inspection.MaxBanSeconds {
		t.Fatalf("%+v", ban)
	}
}

// PHP RequestedBansTest: "denies but never bans an internal address, where a proxy sits"
func TestRequestedBansDeniesButNeverBansAnInternalAddress(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.20.0.5", "192.168.1.1", "100.64.0.9", "169.254.1.1", "::1", "fd00::5", "fe80::1"} {
		f := newRequestedFixture(t)
		if f.ban(t, visitor(t, ip), inspection.Deny(enums.ReasonHoneypot, "", nil, forGood())) != nil || count(t, f.rules) != 0 || !f.bans.IsInternal(ip) {
			t.Errorf("%s", ip)
		}
	}
}

// PHP RequestedBansTest: "bans a public address"
func TestRequestedBansBansAPublicAddress(t *testing.T) {
	for _, ip := range []string{"8.8.8.8", "172.32.0.1", "2001:4860::1", "203.0.113.7"} {
		f := newRequestedFixture(t)
		if f.bans.IsInternal(ip) || f.ban(t, visitor(t, ip), inspection.Deny(enums.ReasonHoneypot, "", nil, banFor(t, 60))) == nil {
			t.Errorf("%s", ip)
		}
	}
}

// PHP RequestedBansTest: "bans nobody for a verdict that does not ask"
func TestRequestedBansBansNobodyForAVerdictThatDoesNotAsk(t *testing.T) {
	for name, verdict := range map[string]*inspection.Verdict{
		"a plain deny": inspection.Deny(enums.ReasonIPDenied, "", nil, nil),
		"a challenge":  inspection.Challenge(enums.ReasonHoneypot, "", map[string]any{"ban_seconds": 60}),
		"an allow":     inspection.Allow(enums.ReasonIPAllowed, ""),
		// A context key is information, never a request.
		"ban_seconds in the context": inspection.Deny(enums.ReasonHoneypot, "", map[string]any{"ban_seconds": 60}, nil),
		"a stored rule":              inspection.Deny(enums.ReasonManualBan, "", map[string]any{inspection.ContextStoredRule: "deny"}, banFor(t, 60)),
		// Only an administrator bans manually: a stage giving that reason would be pushed to the edge first.
		"a stage giving the manual ban's reason": inspection.Deny(enums.ReasonManualBan, "", nil, banFor(t, 60)),
		"a deny without a reason":                inspection.Deny("", "", nil, banFor(t, 60)),
	} {
		f := newRequestedFixture(t)
		if f.ban(t, f.visitor, verdict) != nil || count(t, f.rules) != 0 {
			t.Errorf("%s", name)
		}
	}
}

// PHP RequestedBansTest: "says whether it would store the ban, for the dry run"
func TestRequestedBansSaysWhetherItWouldStoreTheBan(t *testing.T) {
	f := newRequestedFixture(t)
	verdict := inspection.Deny(enums.ReasonHoneypot, "", nil, banFor(t, 60))
	if !f.bans.Asks(f.visitor, verdict) || f.bans.Asks(visitor(t, "10.0.0.7"), verdict) ||
		f.bans.Asks(f.visitor, inspection.Deny(enums.ReasonHoneypot, "", nil, nil)) || count(t, f.rules) != 0 {
		t.Fatal("asks")
	}
}

// PHP RequestedBansTest: "refuses to attach a ban to a verdict other than a
// deny": not applicable, only inspection.Deny takes a ban.

// PHP RequestedBansTest: "keeps an allow, or a ban that lasts at least as long"
func TestRequestedBansKeepsAnAllowOrABanThatLastsAtLeastAsLong(t *testing.T) {
	now := clock.At(1_700_000_000)
	for name, existing := range map[string]func() (rules.Rule, error){
		"an allow":       func() (rules.Rule, error) { return rules.Allow("192.0.2.1", now, time.Time{}) },
		"a ban for good": func() (rules.Rule, error) { return rules.Deny("192.0.2.1", enums.ReasonManualBan, now, time.Time{}) },
		"a longer ban":   func() (rules.Rule, error) { return rules.Deny("192.0.2.1", enums.ReasonManualBan, now, plus(now, 601)) },
		"as long a ban":  func() (rules.Rule, error) { return rules.Deny("192.0.2.1", enums.ReasonManualBan, now, plus(now, 600)) },
		// Its reason, the audit trail and its place at the edge stay.
		"a shorter manual ban": func() (rules.Rule, error) { return rules.Deny("192.0.2.1", enums.ReasonManualBan, now, plus(now, 60)) },
		"a longer automatic ban": func() (rules.Rule, error) {
			return rules.Deny("192.0.2.1", enums.ReasonSecondlyLimit, now, plus(now, 601))
		},
	} {
		f := newRequestedFixture(t)
		kept := save(t, f.rules)(existing())
		if f.ban(t, f.visitor, inspection.Deny(enums.ReasonHoneypot, "", nil, banFor(t, 600))) != nil {
			t.Errorf("%s: replaced", name)
		}
		if got := find(t, f.rules, "192.0.2.1"); !reflect.DeepEqual(*got, kept) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// PHP RequestedBansTest: "replaces a temporary ban, or a shorter one"
func TestRequestedBansReplacesATemporaryBanOrAShorterOne(t *testing.T) {
	now := clock.At(1_700_000_000)
	for name, c := range map[string]struct {
		existing func() (rules.Rule, error)
		seconds  int64
	}{
		"a temporary ban, which a CAPTCHA lifts": {func() (rules.Rule, error) {
			return rules.TemporaryDeny("192.0.2.1", enums.ReasonHourlyLimit, now, plus(now, 7200))
		}, 600},
		"a shorter automatic ban": {func() (rules.Rule, error) {
			return rules.Deny("192.0.2.1", enums.ReasonHoneypot, now, plus(now, 60))
		}, 600},
		"an expiring automatic ban by one for good": {func() (rules.Rule, error) {
			return rules.Deny("192.0.2.1", enums.ReasonSecondlyLimit, now, plus(now, 9999))
		}, 0},
	} {
		f := newRequestedFixture(t)
		save(t, f.rules)(c.existing())
		request := forGood()
		if c.seconds > 0 {
			request = banFor(t, c.seconds)
		}
		ban := f.ban(t, f.visitor, inspection.Deny(enums.ReasonHoneypot, "", nil, request))
		if ban == nil || ban.Reason() != enums.ReasonHoneypot || !reflect.DeepEqual(find(t, f.rules, "192.0.2.1"), ban) {
			t.Errorf("%s: %+v", name, ban)
		}
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "is stored at the third request of a window, each denied all the same"
func TestRequestedBansWaitingIsStoredAtTheThirdRequestOfAWindow(t *testing.T) {
	f := newWaitingFixture(t)
	for range 2 {
		if f.ban(t, f.visitor, f.verdict) != nil {
			t.Fatal("banned early")
		}
	}
	if count(t, f.rules) != 0 {
		t.Fatal("banned early")
	}
	if ban := f.ban(t, f.visitor, f.verdict); ban == nil || ban.Reason() != enums.ReasonScanProbe {
		t.Fatal("not banned at the third")
	}
	if got := find(t, f.rules, "192.0.2.1"); got.ExpiresAt().Unix() != 1_700_000_000+3600 {
		t.Fatal(got.ExpiresAt())
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "counts each address and each reason apart"
func TestRequestedBansWaitingCountsEachAddressAndEachReasonApart(t *testing.T) {
	f := newWaitingFixture(t)
	other := visitor(t, "192.0.2.2")
	honeypot := inspection.Deny(enums.ReasonHoneypot, "", nil, waiting(t, 3600, 3, 600))
	f.ban(t, f.visitor, f.verdict)
	f.ban(t, f.visitor, f.verdict)
	f.ban(t, f.visitor, honeypot)
	f.ban(t, other, f.verdict)
	f.ban(t, other, honeypot)
	if count(t, f.rules) != 0 || f.ban(t, f.visitor, f.verdict) == nil || find(t, f.rules, "192.0.2.2") != nil {
		t.Fatal("counted together")
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "adds up the window before, and starts again two windows on"
func TestRequestedBansWaitingAddsUpTheWindowBefore(t *testing.T) {
	f := newWaitingFixture(t)
	// The windows are aligned to the epoch: 1_700_000_000 is 200 seconds into one of 600.
	f.ban(t, f.visitor, f.verdict)
	f.ban(t, f.visitor, f.verdict)
	f.clock.Advance(400 * time.Second)
	if ban := f.ban(t, f.visitor, f.verdict); ban == nil || ban.Reason() != enums.ReasonScanProbe {
		t.Fatal("window before not added")
	}
	if n := f.counter(t, "shieldon:ban_after:scan_probe:600:2833334:192.0.2.1"); n != 1 {
		t.Fatal(n)
	}
	other := visitor(t, "192.0.2.9")
	f.ban(t, other, f.verdict)
	f.ban(t, other, f.verdict)
	f.clock.Advance(1200 * time.Second)
	if f.ban(t, other, f.verdict) != nil {
		t.Fatal("two windows on")
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "asks each address once a window, so requests arriving together store one ban"
func TestRequestedBansWaitingAsksEachAddressOnceAWindow(t *testing.T) {
	f := newWaitingFixture(t)
	for range 3 {
		f.ban(t, f.visitor, f.verdict)
	}
	// Lifted by hand: the address is not banned again in this window.
	if _, err := f.rules.Delete(context.Background(), "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if f.ban(t, f.visitor, f.verdict) != nil || count(t, f.rules) != 0 {
		t.Fatal("banned again")
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "counts an IPv6 network as one client, banning each address of it past the count"
func TestRequestedBansWaitingCountsAnIPv6NetworkAsOneClient(t *testing.T) {
	f := newWaitingFixture(t)
	address := func(n int) *inspection.Visitor { return visitor(t, fmt.Sprintf("2001:db8:1:2::%d", n)) }
	if f.ban(t, address(1), f.verdict) != nil || f.ban(t, address(2), f.verdict) != nil {
		t.Fatal("banned early")
	}
	if ban := f.ban(t, address(3), f.verdict); ban == nil || ban.IP() != "2001:db8:1:2::3" {
		t.Fatal("third")
	}
	if ban := f.ban(t, address(4), f.verdict); ban == nil || ban.IP() != "2001:db8:1:2::4" {
		t.Fatal("fourth")
	}
	// Another /64 counts apart.
	if f.ban(t, visitor(t, "2001:db8:1:3::1"), f.verdict) != nil {
		t.Fatal("other network")
	}
	narrow := rules.NewRequestedBans(f.rules, f.clock, storage.NewInMemoryCounterStore(f.clock), 128)
	for n := 5; n <= 7; n++ {
		if ban, err := narrow.Ban(context.Background(), address(n), f.verdict); ban != nil || err != nil {
			t.Fatalf("%d: %v %v", n, ban, err)
		}
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "counts nothing for an internal address, or a verdict that asks for no ban"
func TestRequestedBansWaitingCountsNothingForAnInternalAddress(t *testing.T) {
	f := newWaitingFixture(t)
	f.ban(t, visitor(t, "10.0.0.7"), f.verdict)
	f.ban(t, f.visitor, inspection.Deny(enums.ReasonScanProbe, "", nil, nil))
	if f.counter(t, "shieldon:ban_after:scan_probe:600:2833333:10.0.0.7") != 0 || f.counter(t, "shieldon:ban_after:scan_probe:600:2833333:192.0.2.1") != 0 {
		t.Fatal("counted")
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "is stored at the first request without a counter store"
func TestRequestedBansWaitingIsStoredAtTheFirstRequestWithoutACounterStore(t *testing.T) {
	f := newWaitingFixture(t)
	bans := rules.NewRequestedBans(f.rules, f.clock, nil, 64)
	if ban, err := bans.Ban(context.Background(), f.visitor, f.verdict); err != nil || ban == nil || ban.Reason() != enums.ReasonScanProbe {
		t.Fatalf("%v %v", ban, err)
	}
}

// PHP RequestedBansTest: "a ban that waits for several requests" / "counts nothing for a ban at the first request"
func TestRequestedBansWaitingCountsNothingForABanAtTheFirstRequest(t *testing.T) {
	f := newWaitingFixture(t)
	if f.ban(t, f.visitor, inspection.Deny(enums.ReasonScanProbe, "", nil, banFor(t, 60))) == nil {
		t.Fatal("not banned")
	}
	if f.counter(t, "shieldon:ban_after:scan_probe:600:2833333:192.0.2.1") != 0 {
		t.Fatal("counted")
	}
}

// PHP RequestedBansTest: the "through the firewall" cases are in the root
// package's firewall_requested_bans_test.go, next to the Firewall.

// Go: a failing store stops the ban with its error.
func TestRequestedBansReturnsTheStoreErrors(t *testing.T) {
	ctx := context.Background()
	for failAt := 1; failAt <= 3; failAt++ {
		f := newWaitingFixture(t)
		var counters contracts.CounterStore = &fakes.FlakyCounters{Inner: f.counters, FailAt: failAt}
		bans := rules.NewRequestedBans(f.rules, f.clock, counters, 64)
		var err error
		for range 3 {
			if _, err = bans.Ban(ctx, f.visitor, f.verdict); err != nil {
				break
			}
		}
		if !errors.Is(err, fakes.ErrFlaky) {
			t.Fatalf("counter call %d: %v", failAt, err)
		}
	}
	for failAt := 1; failAt <= 2; failAt++ {
		f := newRequestedFixture(t)
		bans := rules.NewRequestedBans(&flakyRules{RuleRepository: f.rules, t: t, failAt: failAt}, f.clock, nil, 64)
		if ban, err := bans.Ban(ctx, f.visitor, inspection.Deny(enums.ReasonHoneypot, "", nil, forGood())); ban != nil || !errors.Is(err, errFlaky) {
			t.Fatalf("rule call %d: %v %v", failAt, ban, err)
		}
	}
}

// Go: the internal ranges are PHP's RequestedBans::INTERNAL, a copy each
// time.
func TestRequestedBansInternalRanges(t *testing.T) {
	ranges := rules.InternalRanges()
	if len(ranges) != 11 || ranges[0] != "0.0.0.0/8" || ranges[10] != "fe80::/10" {
		t.Fatal(ranges)
	}
	ranges[0] = "changed"
	if rules.InternalRanges()[0] != "0.0.0.0/8" {
		t.Fatal("not a copy")
	}
}
