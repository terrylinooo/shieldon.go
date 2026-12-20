package filters_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/storage"
)

type frequencyFixture struct {
	clock *clock.Frozen
	store *storage.InMemoryCounterStore
}

// 86400 * 20000: the start of a day, a minute, an hour and a second.
func newFrequencyFixture() frequencyFixture {
	c := clock.NewFrozenAt(1_728_000_000)
	return frequencyFixture{clock: c, store: storage.NewInMemoryCounterStore(c)}
}

func (f frequencyFixture) filter(t *testing.T, cfg filters.FrequencyConfig) *filters.FrequencyFilter {
	t.Helper()
	if cfg.IPv6Prefix == 0 {
		cfg.IPv6Prefix = ipnet.DefaultIPv6Prefix
	}
	filter, err := filters.NewFrequencyFilter(f.store, f.clock, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return filter
}

func hits(t *testing.T, filter *filters.FrequencyFilter, times int, address string) []*inspection.Verdict {
	t.Helper()
	verdicts := make([]*inspection.Verdict, times)
	for i := range verdicts {
		verdicts[i] = inspect(t, filter, ip(t, address))
	}
	return verdicts
}

// PHP FrequencyFilterTest: "challenges the request that goes over the per-second limit"
func TestFrequencyFilterChallengesTheRequestThatGoesOverThePerSecondLimit(t *testing.T) {
	f := newFrequencyFixture()
	verdicts := hits(t, f.filter(t, filters.FrequencyConfig{PerSecond: ptr(2)}), 3, "192.0.2.1")
	if verdicts[0] != nil || verdicts[1] != nil {
		t.Fatal("first two")
	}
	v := verdicts[2]
	if v.Action() != enums.ActionChallenge || v.Reason() != enums.ReasonSecondlyLimit ||
		!reflect.DeepEqual(v.Context(), map[string]any{"limit": 2, "period": 1, "retry_after": 1}) {
		t.Fatalf("%v", v.Context())
	}
}

// PHP FrequencyFilterTest: "starts a new window when the period rolls over"
func TestFrequencyFilterStartsANewWindowWhenThePeriodRollsOver(t *testing.T) {
	f := newFrequencyFixture()
	filter := f.filter(t, filters.FrequencyConfig{PerMinute: ptr(2)})
	hits(t, filter, 2, "192.0.2.1")
	f.clock.Advance(59 * time.Second)
	if retry, _ := inspect(t, filter, ip(t, "192.0.2.1")).ContextValue("retry_after"); retry != 1 {
		t.Fatal(retry)
	}
	f.clock.Advance(time.Second)
	if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
		t.Fatal("new window")
	}
}

// PHP FrequencyFilterTest: "uses the reason of the window that tripped"
func TestFrequencyFilterUsesTheReasonOfTheWindowThatTripped(t *testing.T) {
	for name, c := range map[string]struct {
		advance time.Duration
		reason  enums.Reason
	}{
		"second": {0, enums.ReasonSecondlyLimit},
		"minute": {time.Second, enums.ReasonMinutelyLimit},
		"hour":   {time.Minute, enums.ReasonHourlyLimit},
		"day":    {time.Hour, enums.ReasonDailyLimit},
	} {
		f := newFrequencyFixture()
		cfg := filters.FrequencyConfig{PerSecond: ptr(100), PerMinute: ptr(100), PerHour: ptr(100), PerDay: ptr(100)}
		switch name {
		case "second":
			cfg.PerSecond = ptr(2)
		case "minute":
			cfg.PerMinute = ptr(2)
		case "hour":
			cfg.PerHour = ptr(2)
		default:
			cfg.PerDay = ptr(2)
		}
		filter := f.filter(t, cfg)
		for range 2 {
			if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
				t.Fatalf("%s: early", name)
			}
			f.clock.Advance(c.advance)
		}
		if got := inspect(t, filter, ip(t, "192.0.2.1")); got == nil || got.Reason() != c.reason {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// PHP FrequencyFilterTest: "keeps counting every window while a client is over a limit"
func TestFrequencyFilterKeepsCountingEveryWindowWhileAClientIsOverALimit(t *testing.T) {
	f := newFrequencyFixture()
	filter := f.filter(t, filters.FrequencyConfig{PerSecond: ptr(1), PerDay: ptr(5)})
	for range 4 {
		hits(t, filter, 2, "192.0.2.1")
		f.clock.Advance(time.Second)
	}
	// 8 requests today: the day limit trips even though this second is fresh.
	if got := inspect(t, filter, ip(t, "192.0.2.1")); got == nil || got.Reason() != enums.ReasonDailyLimit {
		t.Fatal(got)
	}
}

// PHP FrequencyFilterTest: "reports the tripped window that blocks the client longest"
func TestFrequencyFilterReportsTheTrippedWindowThatBlocksTheClientLongest(t *testing.T) {
	f := newFrequencyFixture()
	filter := f.filter(t, filters.FrequencyConfig{PerSecond: ptr(1), PerMinute: ptr(100), PerDay: ptr(2)})
	hits(t, filter, 2, "192.0.2.1")
	// Ten seconds later, the second request of that second is over both the second and the day limit.
	f.clock.Advance(10 * time.Second)
	hits(t, filter, 1, "192.0.2.1")
	verdict := inspect(t, filter, ip(t, "192.0.2.1"))
	if verdict.Reason() != enums.ReasonDailyLimit || !reflect.DeepEqual(verdict.Context(), map[string]any{"limit": 2, "period": 86400, "retry_after": 86390}) {
		t.Fatalf("%v %v", verdict.Reason(), verdict.Context())
	}
}

// PHP FrequencyFilterTest: "counts each client separately"
func TestFrequencyFilterCountsEachClientSeparately(t *testing.T) {
	f := newFrequencyFixture()
	filter := f.filter(t, filters.FrequencyConfig{PerSecond: ptr(1)})
	if inspect(t, filter, ip(t, "192.0.2.1")) != nil || inspect(t, filter, ip(t, "192.0.2.2")) != nil || inspect(t, filter, ip(t, "192.0.2.1")) == nil {
		t.Fatal("clients")
	}
}

// PHP FrequencyFilterTest: "counts an IPv6 /64 as one client by default"
func TestFrequencyFilterCountsAnIPv6Slash64AsOneClientByDefault(t *testing.T) {
	f := newFrequencyFixture()
	filter := f.filter(t, filters.FrequencyConfig{PerSecond: ptr(1)})
	perAddress, err := filters.NewFrequencyFilter(storage.NewInMemoryCounterStore(f.clock), f.clock, filters.FrequencyConfig{PerSecond: ptr(1), IPv6Prefix: 128})
	if err != nil {
		t.Fatal(err)
	}
	if inspect(t, filter, ip(t, "2001:db8:1:2::a")) != nil {
		t.Fatal("first")
	}
	if got := inspect(t, filter, ip(t, "2001:db8:1:2::b")); got == nil || got.Reason() != enums.ReasonSecondlyLimit {
		t.Fatal("same /64")
	}
	if inspect(t, perAddress, ip(t, "2001:db8:1:2::a")) != nil || inspect(t, perAddress, ip(t, "2001:db8:1:2::b")) != nil {
		t.Fatal("per address")
	}
}

// PHP FrequencyFilterTest: "does nothing when every limit is off"
func TestFrequencyFilterDoesNothingWhenEveryLimitIsOff(t *testing.T) {
	f := newFrequencyFixture()
	filter, err := filters.NewFrequencyFilter(f.store, f.clock, filters.DefaultFrequencyConfig())
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range hits(t, filter, 100, "192.0.2.1") {
		if v != nil {
			t.Fatalf("%d", i)
		}
	}
}

// PHP FrequencyFilterTest: "rejects limits below one"
func TestFrequencyFilterRejectsLimitsBelowOne(t *testing.T) {
	f := newFrequencyFixture()
	_, err := filters.NewFrequencyFilter(f.store, f.clock, filters.FrequencyConfig{PerHour: ptr(0), IPv6Prefix: 64})
	if !errors.Is(err, filters.ErrInvalidArgument) || err.Error() != "Frequency limits must be at least 1 or null, 0 given." {
		t.Fatal(err)
	}
}

// PHP FrequencyFilterTest: "rejects an IPv6 prefix outside 1 to 128"
func TestFrequencyFilterRejectsAnIPv6PrefixOutside1To128(t *testing.T) {
	f := newFrequencyFixture()
	for _, prefix := range []int{0, 129} {
		_, err := filters.NewFrequencyFilter(f.store, f.clock, filters.FrequencyConfig{PerSecond: ptr(1), IPv6Prefix: prefix})
		if !errors.Is(err, filters.ErrInvalidArgument) || !errors.Is(err, ipnet.ErrInvalidIPv6Prefix) {
			t.Errorf("%d: %v", prefix, err)
		}
	}
}

// PHP FrequencyFilterTest: "starts every window of the client over when reset"
func TestFrequencyFilterStartsEveryWindowOfTheClientOverWhenReset(t *testing.T) {
	f := newFrequencyFixture()
	filter := f.filter(t, filters.FrequencyConfig{PerSecond: ptr(2), PerMinute: ptr(3)})
	hits(t, filter, 3, "192.0.2.1")
	hits(t, filter, 1, "192.0.2.2")
	reset(t, filter, ip(t, "192.0.2.1"))
	if got := hits(t, filter, 2, "192.0.2.1"); got[0] != nil || got[1] != nil {
		t.Fatal("after reset")
	}
	if got := hits(t, filter, 1, "192.0.2.1"); got[0] == nil || got[0].Action() != enums.ActionChallenge {
		t.Fatal("third after reset")
	}
	ctx := context.Background()
	if n, _ := f.store.Get(ctx, "shieldon:frequency:1:1728000000:192.0.2.2"); n != 1 {
		t.Fatal(n)
	}
	if n, _ := f.store.Get(ctx, "shieldon:frequency:60:28800000:192.0.2.2"); n != 1 {
		t.Fatal(n)
	}
}

// Go: a failing counter store stops the filter with its error.
func TestFrequencyFilterReturnsTheStoreError(t *testing.T) {
	f := newFrequencyFixture()
	filter, _ := filters.NewFrequencyFilter(&fakes.FlakyCounters{Inner: f.store, FailAt: 1}, f.clock, filters.FrequencyConfig{PerSecond: ptr(1), IPv6Prefix: 64})
	if _, err := filter.Inspect(context.Background(), ip(t, "192.0.2.1")); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
	if err := filter.Reset(context.Background(), ip(t, "192.0.2.1")); err != nil {
		t.Fatal(err)
	}
	filter, _ = filters.NewFrequencyFilter(&fakes.FlakyCounters{Inner: f.store, FailAt: 1}, f.clock, filters.FrequencyConfig{PerSecond: ptr(1), IPv6Prefix: 64})
	if err := filter.Reset(context.Background(), ip(t, "192.0.2.1")); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
}

// Go: Window refuses a length below a second.
func TestWindowRefusesALengthBelowOneSecond(t *testing.T) {
	f := newFrequencyFixture()
	_, err := filters.NewWindow(f.store, f.clock, 0)
	if !errors.Is(err, filters.ErrInvalidArgument) || err.Error() != "A window must last at least one second, 0 given." {
		t.Fatal(err)
	}
	window, _ := filters.NewWindow(f.store, f.clock, 60)
	if window.Seconds() != 60 {
		t.Fatal(window.Seconds())
	}
}
