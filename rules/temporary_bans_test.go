package rules_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

type temporaryFixture struct {
	clock   *clock.Frozen
	rules   *storage.InMemoryRuleRepository
	bans    *rules.TemporaryBans
	visitor *inspection.Visitor
}

func newTemporaryFixture(t *testing.T) temporaryFixture {
	f := temporaryFixture{clock: clock.NewFrozenAt(1_700_000_000)}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	bans, err := rules.NewTemporaryBans(f.rules, f.clock, 600)
	if err != nil {
		t.Fatal(err)
	}
	f.bans = bans
	f.visitor = visitor(t, "192.0.2.1")
	return f
}

// banAndAnnounce is what the Firewall does with a verdict: Ban, then
// Announce a new ban.
func banAndAnnounce(t *testing.T, bans *rules.TemporaryBans, v *inspection.Visitor, verdict *inspection.Verdict) *inspection.Verdict {
	t.Helper()
	ban, err := bans.Ban(context.Background(), v, verdict)
	if err != nil {
		t.Fatal(err)
	}
	if ban == nil {
		return verdict
	}
	return bans.Announce(verdict, *ban)
}

// PHP TemporaryBansTest: "bans a challenged visitor for the reason they were challenged"
func TestTemporaryBansBansAChallengedVisitorForTheReasonTheyWereChallenged(t *testing.T) {
	f := newTemporaryFixture(t)
	banAndAnnounce(t, f.bans, f.visitor, inspection.Challenge(enums.ReasonHourlyLimit, "", nil))
	want, _ := rules.TemporaryDeny("192.0.2.1", enums.ReasonHourlyLimit, f.clock.Now(), plus(f.clock.Now(), 600))
	if got := find(t, f.rules, "192.0.2.1"); got == nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("%+v", got)
	}
}

// PHP TemporaryBansTest: "tells the visitor the ban lasts longer than the window that tripped"
func TestTemporaryBansTellsTheVisitorTheBanLastsLongerThanTheWindow(t *testing.T) {
	f := newTemporaryFixture(t)
	verdict := banAndAnnounce(t, f.bans, f.visitor, inspection.Challenge(enums.ReasonMinutelyLimit, "per minute", map[string]any{"limit": 60, "retry_after": 40}))
	if verdict.Action() != enums.ActionChallenge || verdict.Reason() != enums.ReasonMinutelyLimit || verdict.Detail() != "per minute" ||
		!reflect.DeepEqual(verdict.Context(), map[string]any{"retry_after": 600, "limit": 60}) {
		t.Fatalf("%+v", verdict.Context())
	}
}

// PHP TemporaryBansTest: "keeps a window that outlasts the ban"
func TestTemporaryBansKeepsAWindowThatOutlastsTheBan(t *testing.T) {
	f := newTemporaryFixture(t)
	verdict := banAndAnnounce(t, f.bans, f.visitor, inspection.Challenge(enums.ReasonDailyLimit, "", map[string]any{"retry_after": 80_000}))
	if value, _ := verdict.ContextValue("retry_after"); value != 80_000 {
		t.Fatal(value)
	}
}

// PHP TemporaryBansTest: "ignores verdicts that are not challenges"
func TestTemporaryBansIgnoresVerdictsThatAreNotChallenges(t *testing.T) {
	for name, verdict := range map[string]*inspection.Verdict{
		"allow":                      inspection.Allow("", ""),
		"deny":                       inspection.Deny(enums.ReasonIPDenied, "", nil, nil),
		"queue":                      inspection.Queue(enums.ReasonOnlineLimitReached, nil),
		"a challenge without reason": inspection.Challenge("", "", nil),
	} {
		f := newTemporaryFixture(t)
		if banAndAnnounce(t, f.bans, f.visitor, verdict) != verdict || count(t, f.rules) != 0 {
			t.Errorf("%s", name)
		}
	}
}

// PHP TemporaryBansTest: "keeps a rule the visitor already has"
func TestTemporaryBansKeepsARuleTheVisitorAlreadyHas(t *testing.T) {
	f := newTemporaryFixture(t)
	now := f.clock.Now()
	existing := save(t, f.rules)(rules.NewRule("192.0.2.1", enums.RuleTypeTemporaryDeny, enums.ReasonMinutelyLimit, now, plus(now, 60), 4, time.Time{}))
	f.clock.Advance(10 * time.Second)
	verdict := inspection.Challenge(enums.ReasonHourlyLimit, "", map[string]any{"retry_after": 30})
	if banAndAnnounce(t, f.bans, f.visitor, verdict) != verdict {
		t.Fatal("announced")
	}
	if got := find(t, f.rules, "192.0.2.1"); got == nil || !reflect.DeepEqual(*got, existing) {
		t.Fatalf("%+v", got)
	}
}

// PHP TemporaryBansTest: "does not look the visitor up again when a stored rule challenged them"
func TestTemporaryBansDoesNotLookTheVisitorUpAgainWhenAStoredRuleChallengedThem(t *testing.T) {
	f := newTemporaryFixture(t)
	bans, _ := rules.NewTemporaryBans(&flakyRules{t: t, strict: true}, f.clock, 600)
	banAndAnnounce(t, bans, f.visitor, inspection.Challenge(enums.ReasonMinutelyLimit, "rule list", map[string]any{inspection.ContextStoredRule: string(enums.RuleTypeTemporaryDeny)}))
}

// PHP TemporaryBansTest: "replaces an expired rule"
func TestTemporaryBansReplacesAnExpiredRule(t *testing.T) {
	f := newTemporaryFixture(t)
	now := f.clock.Now()
	save(t, f.rules)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, now, plus(now, 60)))
	f.clock.Advance(60 * time.Second)
	banAndAnnounce(t, f.bans, f.visitor, inspection.Challenge(enums.ReasonHourlyLimit, "", nil))
	if got := find(t, f.rules, "192.0.2.1"); got == nil || got.Reason() != enums.ReasonHourlyLimit {
		t.Fatalf("%+v", got)
	}
}

// PHP TemporaryBansTest: "rejects a ban shorter than a second"
func TestTemporaryBansRejectsABanShorterThanASecond(t *testing.T) {
	f := newTemporaryFixture(t)
	_, err := rules.NewTemporaryBans(f.rules, f.clock, 0)
	if !errors.Is(err, rules.ErrInvalidArgument) || err.Error() != "A temporary ban must last at least one second, 0 given." {
		t.Fatal(err)
	}
}

// PHP TemporaryBansTest: "keeps a visitor who tripped a filter challenged,
// then bans them for good when they hammer on", through the Firewall.
func TestTemporaryBansKeepsAVisitorChallengedThenBansThemForGoodWhenTheyHammerOn(t *testing.T) {
	f := newTemporaryFixture(t)
	ctx := context.Background()
	escalation, _ := rules.NewEscalation(10, 5, 1800)
	two := 2
	frequency, err := filters.NewFrequencyFilter(storage.NewInMemoryCounterStore(f.clock), f.clock, filters.FrequencyConfig{PerSecond: &two, IPv6Prefix: 64})
	if err != nil {
		t.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(checks.NewRuleListRule(f.rules, f.clock, &escalation), frequency)
	wall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(f.bans), shieldon.WithClock(f.clock))
	firewall := func() *inspection.Verdict {
		verdict, err := wall.Inspect(ctx, f.visitor)
		if err != nil {
			t.Fatal(err)
		}
		return verdict
	}
	for range 2 {
		if firewall().Action() != enums.ActionAllow {
			t.Fatal("first two allowed")
		}
	}
	verdict := firewall()
	if retry, _ := verdict.ContextValue("retry_after"); verdict.Action() != enums.ActionChallenge || retry != 600 {
		t.Fatalf("%v %v", verdict.Action(), retry)
	}
	if got := find(t, f.rules, "192.0.2.1"); got == nil || got.Type() != enums.RuleTypeTemporaryDeny {
		t.Fatal("temporary ban")
	}
	// The second window has closed, but the ban keeps the challenge.
	f.clock.Advance(time.Second)
	verdict = firewall()
	if retry, _ := verdict.ContextValue("retry_after"); verdict.Reason() != enums.ReasonSecondlyLimit || retry != 599 {
		t.Fatalf("%v %v", verdict.Reason(), retry)
	}
	for i := 2; i < 10; i++ {
		if firewall().Action() != enums.ActionChallenge {
			t.Fatalf("attempt %d", i)
		}
	}
	verdict = firewall()
	if verdict.Action() != enums.ActionDeny || verdict.Reason() != enums.ReasonSecondlyLimit {
		t.Fatalf("%v", verdict.Action())
	}
	if got := find(t, f.rules, "192.0.2.1"); got == nil || got.Type() != enums.RuleTypeDeny {
		t.Fatal("escalated")
	}
}

// Go: a failing store stops the ban with its error.
func TestTemporaryBansReturnsTheStoreError(t *testing.T) {
	for failAt := 1; failAt <= 2; failAt++ {
		f := newTemporaryFixture(t)
		bans, _ := rules.NewTemporaryBans(&flakyRules{RuleRepository: f.rules, t: t, failAt: failAt}, f.clock, 600)
		ban, err := bans.Ban(context.Background(), f.visitor, inspection.Challenge(enums.ReasonHourlyLimit, "", nil))
		if ban != nil || !errors.Is(err, errFlaky) {
			t.Fatalf("fail at %d: %v %v", failAt, ban, err)
		}
	}
}

// Go: a ban for good (an escalated rule) announces the ban's own length.
func TestTemporaryBansAnnouncesItsLengthForABanWithoutExpiry(t *testing.T) {
	f := newTemporaryFixture(t)
	ban, _ := rules.Deny("192.0.2.1", enums.ReasonHourlyLimit, f.clock.Now(), time.Time{})
	verdict := f.bans.Announce(inspection.Challenge(enums.ReasonHourlyLimit, "", map[string]any{"retry_after": "soon"}), ban)
	if retry, _ := verdict.ContextValue("retry_after"); retry != 600 {
		t.Fatal(retry)
	}
}

// Regression: a ban longer than time.Duration holds (about 292 years) used
// to overflow into an expiry before now, and an empty rule was stored.
func TestTemporaryBansBansForLongerThanADurationHolds(t *testing.T) {
	f := newTemporaryFixture(t)
	const seconds = 10_000_000_000
	bans, err := rules.NewTemporaryBans(f.rules, f.clock, seconds)
	if err != nil {
		t.Fatal(err)
	}
	ban, err := bans.Ban(context.Background(), f.visitor, inspection.Challenge(enums.ReasonHourlyLimit, "", nil))
	if err != nil || ban == nil {
		t.Fatal(ban, err)
	}
	now := f.clock.Now()
	if ban.IP() != "192.0.2.1" || ban.Type() != enums.RuleTypeTemporaryDeny || ban.ExpiresAt().Unix() != now.Unix()+seconds {
		t.Fatalf("%+v", ban)
	}
	if got := find(t, f.rules, "192.0.2.1"); got == nil || !reflect.DeepEqual(*got, *ban) {
		t.Fatalf("%+v", got)
	}
}

// An expiry past the last representable second is an error, not an empty
// rule.
func TestTemporaryBansReportsAnExpiryThatOverflows(t *testing.T) {
	f := newTemporaryFixture(t)
	bans, err := rules.NewTemporaryBans(f.rules, f.clock, math.MaxInt)
	if err != nil {
		t.Fatal(err)
	}
	ban, err := bans.Ban(context.Background(), f.visitor, inspection.Challenge(enums.ReasonHourlyLimit, "", nil))
	if ban != nil || !errors.Is(err, rules.ErrInvalidArgument) {
		t.Fatal(ban, err)
	}
	if n := count(t, f.rules); n != 0 {
		t.Fatal(n)
	}
}
