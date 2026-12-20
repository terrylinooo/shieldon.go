package alerts_test

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

// throttleFixture is PHP AlertThrottleTest's beforeEach: the start of a
// 10-minute window.
type throttleFixture struct {
	clock    *clock.Frozen
	counters *storage.InMemoryCounterStore
	throttle *alerts.Throttle
}

func newThrottleFixture(t *testing.T) *throttleFixture {
	t.Helper()
	c := clock.NewFrozenAt(1_700_000_400)
	counters := storage.NewInMemoryCounterStore(c)
	return &throttleFixture{clock: c, counters: counters, throttle: newThrottle(t, counters, c, alerts.DefaultThrottleConfig())}
}

func newThrottle(t *testing.T, counters contracts.CounterStore, c contracts.Clock, cfg alerts.ThrottleConfig) *alerts.Throttle {
	t.Helper()
	return must[*alerts.Throttle](t)(alerts.NewThrottle(counters, c, cfg))
}

func throttleConfig(change func(*alerts.ThrottleConfig)) alerts.ThrottleConfig {
	cfg := alerts.DefaultThrottleConfig()
	change(&cfg)
	return cfg
}

func (f *throttleFixture) advance(seconds int) { f.clock.Advance(time.Duration(seconds) * time.Second) }

func hit(t *testing.T, throttle *alerts.Throttle, kind enums.AlertKind) alerts.ThrottleDecision {
	t.Helper()
	return must[alerts.ThrottleDecision](t)(throttle.Hit(t.Context(), kind))
}

func due(t *testing.T, throttle *alerts.Throttle, kinds ...enums.AlertKind) []alerts.Suppressed {
	t.Helper()
	return must[[]alerts.Suppressed](t)(throttle.Due(t.Context(), kinds))
}

func (f *throttleFixture) increment(t *testing.T, key string) {
	t.Helper()
	must[int](t)(f.counters.Increment(t.Context(), key, 4200))
}

// summaries returns kind, count, from and until of each summary.
func summaries(list []alerts.Suppressed) []string {
	out := []string{}
	for _, s := range list {
		out = append(out, fmt.Sprintf("%s %d %d %d", s.Kind(), s.Count(), s.From().Unix(), s.Until().Unix()))
	}
	return out
}

func sameSummaries(t *testing.T, got []alerts.Suppressed, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if s := summaries(got); !reflect.DeepEqual(s, want) {
		t.Errorf("summaries = %q, want %q", s, want)
	}
}

// PHP AlertThrottleTest: "lets the first alert of a kind through per window and holds back the rest"
func TestThrottleLetsTheFirstAlertOfAKindThroughPerWindowAndHoldsBackTheRest(t *testing.T) {
	f := newThrottleFixture(t)
	equal(t, "first", hit(t, f.throttle, enums.AlertKindBanEscalated).Send, true)
	equal(t, "second", hit(t, f.throttle, enums.AlertKindBanEscalated).Send, false)
	equal(t, "other kind", hit(t, f.throttle, enums.AlertKindTemporaryBan).Send, true)

	f.advance(599)
	equal(t, "same window", hit(t, f.throttle, enums.AlertKindBanEscalated).Send, false)
}

// PHP AlertThrottleTest: "reports the held back count once, with the first alert of the next window"
func TestThrottleReportsTheHeldBackCountOnceWithTheFirstAlertOfTheNextWindow(t *testing.T) {
	f := newThrottleFixture(t)
	for range 4 {
		hit(t, f.throttle, enums.AlertKindBanEscalated)
	}
	f.advance(600)
	decision := hit(t, f.throttle, enums.AlertKindBanEscalated)

	equal(t, "send", decision.Send, true)
	if decision.Summary == nil {
		t.Fatal("no summary")
	}
	sameSummaries(t, []alerts.Suppressed{*decision.Summary}, "ban_escalated 3 1700000400 1700001000")
	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated))
}

// PHP AlertThrottleTest: "has no summary when nothing was held back"
func TestThrottleHasNoSummaryWhenNothingWasHeldBack(t *testing.T) {
	f := newThrottleFixture(t)
	hit(t, f.throttle, enums.AlertKindBanEscalated)
	f.advance(600)

	if summary := hit(t, f.throttle, enums.AlertKindBanEscalated).Summary; summary != nil {
		t.Fatal(summary)
	}
	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated))
}

// PHP AlertThrottleTest: "hands out a due summary once, across workers sharing the store"
func TestThrottleHandsOutADueSummaryOnceAcrossWorkersSharingTheStore(t *testing.T) {
	f := newThrottleFixture(t)
	for _, kind := range []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindTemporaryBan, enums.AlertKindTemporaryBan} {
		hit(t, f.throttle, kind)
	}
	f.advance(700)
	other := newThrottle(t, f.counters, f.clock, alerts.DefaultThrottleConfig())

	sameSummaries(t, due(t, other, enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindManualBan),
		"ban_escalated 1 1700000400 1700001000", "temporary_ban 2 1700000400 1700001000")
	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan))
	if summary := hit(t, f.throttle, enums.AlertKindBanEscalated).Summary; summary != nil {
		t.Fatal(summary)
	}
}

// PHP AlertThrottleTest: "lets only one worker send the first alert of a window"
func TestThrottleLetsOnlyOneWorkerSendTheFirstAlertOfAWindow(t *testing.T) {
	f := newThrottleFixture(t)
	other := newThrottle(t, f.counters, f.clock, alerts.DefaultThrottleConfig())

	equal(t, "this worker", hit(t, f.throttle, enums.AlertKindManualBan).Send, true)
	equal(t, "other worker", hit(t, other, enums.AlertKindManualBan).Send, false)
}

// PHP AlertThrottleTest: "still reports a window whose summary is late"
func TestThrottleStillReportsAWindowWhoseSummaryIsLate(t *testing.T) {
	f := newThrottleFixture(t)
	for range 3 {
		hit(t, f.throttle, enums.AlertKindBanEscalated)
	}
	f.advance(3 * 600)

	// The scheduled flush skipped two windows; the next one still finds it.
	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated), "ban_escalated 2 1700000400 1700001000")
	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated))
}

// PHP AlertThrottleTest: "sums several late windows into one summary"
func TestThrottleSumsSeveralLateWindowsIntoOneSummary(t *testing.T) {
	f := newThrottleFixture(t)
	hit(t, f.throttle, enums.AlertKindBanEscalated)
	hit(t, f.throttle, enums.AlertKindBanEscalated)
	f.advance(600)
	// Two bans in the next window, counted directly so that no hit claims the first window's summary.
	key := fmt.Sprintf("shieldon:alert:default:ban_escalated:600:%d", 1_700_000_400/600+1)
	f.increment(t, key)
	f.increment(t, key)
	f.advance(600)

	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated), "ban_escalated 2 1700000400 1700001600")
}

// PHP AlertThrottleTest: "reports late summaries with the first alert of a later window, summed into one"
func TestThrottleReportsLateSummariesWithTheFirstAlertOfALaterWindow(t *testing.T) {
	f := newThrottleFixture(t)
	hit(t, f.throttle, enums.AlertKindTemporaryBan)
	hit(t, f.throttle, enums.AlertKindTemporaryBan)
	f.advance(600)
	// The next window's bans, counted directly so that no hit claims the first window's summary.
	key := fmt.Sprintf("shieldon:alert:default:temporary_ban:600:%d", 1_700_000_400/600+1)
	for range 3 {
		f.increment(t, key)
	}
	f.advance(2 * 600)

	decision := hit(t, f.throttle, enums.AlertKindTemporaryBan)
	equal(t, "send", decision.Send, true)
	if decision.Summary == nil {
		t.Fatal("no summary")
	}
	sameSummaries(t, []alerts.Suppressed{*decision.Summary}, "temporary_ban 3 1700000400 1700001600")
}

// PHP AlertThrottleTest: "drops a summary older than the lookback"
func TestThrottleDropsASummaryOlderThanTheLookback(t *testing.T) {
	f := newThrottleFixture(t)
	throttle := newThrottle(t, f.counters, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Lookback = 2 }))

	hit(t, throttle, enums.AlertKindBanEscalated)
	hit(t, throttle, enums.AlertKindBanEscalated)
	f.advance(3 * 600)

	equal(t, "lookback", throttle.Lookback(), 2)
	sameSummaries(t, due(t, throttle, enums.AlertKindBanEscalated))
}

// PHP AlertThrottleTest: "keeps the counts of each scope apart"
func TestThrottleKeepsTheCountsOfEachScopeApart(t *testing.T) {
	f := newThrottleFixture(t)
	ops := newThrottle(t, f.counters, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Scope = "ops" }))
	security := newThrottle(t, f.counters, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Scope = "security" }))

	equal(t, "ops first", hit(t, ops, enums.AlertKindBanEscalated).Send, true)
	equal(t, "ops second", hit(t, ops, enums.AlertKindBanEscalated).Send, false)
	equal(t, "security first", hit(t, security, enums.AlertKindBanEscalated).Send, true)
	equal(t, "default first", hit(t, f.throttle, enums.AlertKindBanEscalated).Send, true)
	equal(t, "scope", security.Scope(), "security")

	f.advance(600)
	sameSummaries(t, due(t, ops, enums.AlertKindBanEscalated), "ban_escalated 1 1700000400 1700001000")
	sameSummaries(t, due(t, security, enums.AlertKindBanEscalated))
	sameSummaries(t, due(t, f.throttle, enums.AlertKindBanEscalated))
}

// PHP AlertThrottleTest: "refuses a malformed scope"
func TestThrottleRefusesAMalformedScope(t *testing.T) {
	for name, scope := range map[string]string{"empty": "", "a colon": "a:b"} {
		_, err := alerts.NewThrottle(storage.NewInMemoryCounterStore(clock.System{}), clock.System{}, throttleConfig(func(c *alerts.ThrottleConfig) { c.Scope = scope }))
		if !errors.Is(err, alerts.ErrInvalidSetting) || err.Error() != `The alert scope must be made of letters, digits, "_", "-" and ".".` {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP AlertThrottleTest: "takes the window length from its argument"
func TestThrottleTakesTheWindowLengthFromItsArgument(t *testing.T) {
	f := newThrottleFixture(t)
	throttle := newThrottle(t, f.counters, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Window = 60 }))

	hit(t, throttle, enums.AlertKindBanEscalated)
	hit(t, throttle, enums.AlertKindBanEscalated)
	f.advance(60)

	equal(t, "window", throttle.Window(), 60)
	sameSummaries(t, due(t, throttle, enums.AlertKindBanEscalated), "ban_escalated 1 1700000400 1700000460")
}

// PHP AlertThrottleTest: "refuses a window or lookback out of bounds, naming the setting"
func TestThrottleRefusesAWindowOrLookbackOutOfBoundsNamingTheSetting(t *testing.T) {
	for name, c := range map[string]struct {
		change       func(*alerts.ThrottleConfig)
		key, message string
	}{
		"a window shorter than a second": {func(c *alerts.ThrottleConfig) { c.Window = 0 }, "window", "The alert window must last at least one second, 0 given."},
		"no lookback":                    {func(c *alerts.ThrottleConfig) { c.Lookback = 0 }, "lookback", "The alert lookback must be from one to 1000 windows, 0 given."},
		"too long a lookback":            {func(c *alerts.ThrottleConfig) { c.Lookback = 1001 }, "lookback", "The alert lookback must be from one to 1000 windows, 1001 given."},
		"counts kept too long": {func(c *alerts.ThrottleConfig) { c.Window, c.Lookback = 31_622_401, 1 }, "window",
			"The alert window (31622401 seconds) times the lookback plus one (2) must not exceed 366 days."},
		"a window that would overflow": {func(c *alerts.ThrottleConfig) { c.Window, c.Lookback = math.MaxInt, 1000 }, "window",
			fmt.Sprintf("The alert window (%d seconds) times the lookback plus one (1001) must not exceed 366 days.", math.MaxInt)},
		"a malformed scope": {func(c *alerts.ThrottleConfig) { c.Scope = "a:b" }, "scope", `The alert scope must be made of letters, digits, "_", "-" and ".".`},
	} {
		_, err := alerts.NewThrottle(storage.NewInMemoryCounterStore(clock.System{}), clock.System{}, throttleConfig(c.change))
		var invalid *alerts.InvalidSettingError
		if !errors.As(err, &invalid) || invalid.Key != c.key || err.Error() != c.message {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP AlertThrottleTest: "accepts the longest lookback and span"
func TestThrottleAcceptsTheLongestLookbackAndSpan(t *testing.T) {
	f := newThrottleFixture(t)
	longest := newThrottle(t, f.counters, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Window, c.Lookback = 60, alerts.MaxLookback }))
	widest := newThrottle(t, f.counters, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Window, c.Lookback = alerts.MaxSpan/2, 1 }))

	equal(t, "longest", hit(t, longest, enums.AlertKindBanEscalated).Send, true)
	equal(t, "widest", hit(t, widest, enums.AlertKindBanEscalated).Send, true)
}

// Go only: each read and write of the store can fail; the error is
// returned, never a decision.
func TestThrottleReturnsTheStoresErrors(t *testing.T) {
	ctx := t.Context()
	for failAt := 1; failAt <= 3; failAt++ {
		f := newThrottleFixture(t)
		hit(t, f.throttle, enums.AlertKindBanEscalated)
		hit(t, f.throttle, enums.AlertKindBanEscalated)
		f.advance(600)
		// Hit: the increment, the read of the window held back, its summary claim.
		flaky := &fakes.FlakyCounters{Inner: f.counters, FailAt: failAt}
		throttle := newThrottle(t, flaky, f.clock, throttleConfig(func(c *alerts.ThrottleConfig) { c.Lookback = 1 }))
		if decision, err := throttle.Hit(ctx, enums.AlertKindBanEscalated); !errors.Is(err, fakes.ErrFlaky) || decision.Send {
			t.Errorf("Hit failing at %d: %v, %v", failAt, decision, err)
		}
	}
	f := newThrottleFixture(t)
	flaky := &fakes.FlakyCounters{Inner: f.counters, FailAt: 1}
	if got, err := newThrottle(t, flaky, f.clock, alerts.DefaultThrottleConfig()).Due(ctx, []enums.AlertKind{enums.AlertKindBanEscalated}); !errors.Is(err, fakes.ErrFlaky) || got != nil {
		t.Errorf("Due: %v, %v", got, err)
	}
}
