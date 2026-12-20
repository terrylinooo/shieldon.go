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
	"github.com/terrylinooo/shieldon.go/storage"
)

func session(t *testing.T, address, id string) *inspection.Visitor {
	return visitor(t, inspection.VisitorParams{IP: address, SessionID: id})
}

func newMultiSession(t *testing.T) (*filters.MultiSessionFilter, *clock.Frozen) {
	c := clock.NewFrozenAt(1_728_000_000)
	cfg := filters.DefaultMultiSessionConfig()
	cfg.Limit, cfg.Window = 2, 600
	filter, err := filters.NewMultiSessionFilter(storage.NewInMemoryCounterStore(c), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return filter, c
}

// PHP MultiSessionFilterTest: "lets a browser that keeps its session through"
func TestMultiSessionFilterLetsABrowserThatKeepsItsSessionThrough(t *testing.T) {
	filter, _ := newMultiSession(t)
	for range 10 {
		if inspect(t, filter, session(t, "192.0.2.1", "abc")) != nil {
			t.Fatal("challenged")
		}
	}
}

// PHP MultiSessionFilterTest: "challenges a client that opens a new session on every request"
func TestMultiSessionFilterChallengesAClientThatOpensANewSessionOnEveryRequest(t *testing.T) {
	filter, _ := newMultiSession(t)
	if inspect(t, filter, session(t, "192.0.2.1", "s1")) != nil || inspect(t, filter, session(t, "192.0.2.1", "s2")) != nil {
		t.Fatal("early")
	}
	verdict := inspect(t, filter, session(t, "192.0.2.1", "s3"))
	if verdict.Action() != enums.ActionChallenge || verdict.Reason() != enums.ReasonTooManySessions ||
		!reflect.DeepEqual(verdict.Context(), map[string]any{"limit": 2, "period": 600}) {
		t.Fatal(verdict.Context())
	}
	// The first sessions keep working; another client is unaffected.
	if inspect(t, filter, session(t, "192.0.2.1", "s1")) != nil || inspect(t, filter, session(t, "192.0.2.2", "s9")) != nil {
		t.Fatal("others")
	}
}

// PHP MultiSessionFilterTest: "forgets sessions idle longer than the window"
func TestMultiSessionFilterForgetsSessionsIdleLongerThanTheWindow(t *testing.T) {
	filter, c := newMultiSession(t)
	inspect(t, filter, session(t, "192.0.2.1", "s1"))
	inspect(t, filter, session(t, "192.0.2.1", "s2"))
	c.Advance(601 * time.Second)
	if inspect(t, filter, session(t, "192.0.2.1", "s3")) != nil {
		t.Fatal("idle sessions kept")
	}
}

// PHP MultiSessionFilterTest: "ignores visitors without a session"
func TestMultiSessionFilterIgnoresVisitorsWithoutASession(t *testing.T) {
	filter, _ := newMultiSession(t)
	for range 5 {
		if inspect(t, filter, ip(t, "192.0.2.1")) != nil || inspect(t, filter, session(t, "192.0.2.1", "")) != nil {
			t.Fatal("challenged")
		}
	}
}

// PHP MultiSessionFilterTest: "rejects a limit or window below one"
func TestMultiSessionFilterRejectsALimitOrWindowBelowOne(t *testing.T) {
	for _, c := range []filters.MultiSessionConfig{{Limit: 0, Window: 600, IPv6Prefix: 64}, {Limit: 5, Window: 0, IPv6Prefix: 64}, {Limit: 5, Window: 600}} {
		if _, err := filters.NewMultiSessionFilter(storage.NewInMemoryCounterStore(nil), c); !errors.Is(err, filters.ErrInvalidArgument) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	_, err := filters.NewMultiSessionFilter(storage.NewInMemoryCounterStore(nil), filters.MultiSessionConfig{Limit: 0, Window: 600, IPv6Prefix: 64})
	if err.Error() != "The session limit and window must be at least 1." {
		t.Fatal(err)
	}
}

// PHP MultiSessionFilterTest: "starts the client over after a passed challenge, and only that client"
func TestMultiSessionFilterStartsTheClientOverAfterAPassedChallenge(t *testing.T) {
	filter, _ := newMultiSession(t)
	for _, id := range []string{"s1", "s2", "s3"} {
		inspect(t, filter, session(t, "192.0.2.1", id))
	}
	inspect(t, filter, session(t, "192.0.2.2", "o1"))
	inspect(t, filter, session(t, "192.0.2.2", "o2"))
	reset(t, filter, ip(t, "192.0.2.1"))
	if inspect(t, filter, session(t, "192.0.2.1", "s3")) != nil || inspect(t, filter, session(t, "192.0.2.1", "s4")) != nil {
		t.Fatal("after reset")
	}
	if got := inspect(t, filter, session(t, "192.0.2.1", "s5")); got == nil || got.Reason() != enums.ReasonTooManySessions {
		t.Fatal("s5")
	}
	if got := inspect(t, filter, session(t, "192.0.2.2", "o3")); got == nil || got.Reason() != enums.ReasonTooManySessions {
		t.Fatal("o3")
	}
}

func newRefererFilter(t *testing.T) *filters.RefererFilter {
	c := clock.NewFrozenAt(1_728_000_000)
	cfg := filters.DefaultRefererConfig()
	cfg.Limit = 2
	filter, err := filters.NewRefererFilter(storage.NewInMemoryCounterStore(c), c, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return filter
}

func withReferer(t *testing.T, referer string) *inspection.Visitor {
	return visitor(t, inspection.VisitorParams{IP: "192.0.2.1", Headers: map[string]string{"Referer": referer}})
}

// PHP RefererFilterTest: "passes requests with a referer without counting them"
func TestRefererFilterPassesRequestsWithARefererWithoutCountingThem(t *testing.T) {
	filter := newRefererFilter(t)
	for range 10 {
		if inspect(t, filter, withReferer(t, "https://example.com/")) != nil {
			t.Fatal("challenged")
		}
	}
}

// PHP RefererFilterTest: "challenges a client that keeps arriving without a referer"
func TestRefererFilterChallengesAClientThatKeepsArrivingWithoutAReferer(t *testing.T) {
	filter := newRefererFilter(t)
	if inspect(t, filter, ip(t, "192.0.2.1")) != nil || inspect(t, filter, withReferer(t, " ")) != nil {
		t.Fatal("early")
	}
	verdict := inspect(t, filter, ip(t, "192.0.2.1"))
	if retry, _ := verdict.ContextValue("retry_after"); verdict.Action() != enums.ActionChallenge || verdict.Reason() != enums.ReasonMissingReferer || retry != 3600 {
		t.Fatal(verdict.Context())
	}
	if inspect(t, filter, ip(t, "192.0.2.2")) != nil {
		t.Fatal("other client")
	}
}

// PHP RefererFilterTest: "rejects a limit below one"
func TestRefererFilterRejectsALimitBelowOne(t *testing.T) {
	for _, cfg := range []filters.RefererConfig{{Limit: 0, Window: 3600, IPv6Prefix: 64}, {Limit: 1, Window: 0, IPv6Prefix: 64}, {Limit: 1, Window: 1}} {
		if _, err := filters.NewRefererFilter(storage.NewInMemoryCounterStore(nil), clock.System{}, cfg); !errors.Is(err, filters.ErrInvalidArgument) {
			t.Errorf("%+v: %v", cfg, err)
		}
	}
	_, err := filters.NewRefererFilter(storage.NewInMemoryCounterStore(nil), clock.System{}, filters.RefererConfig{Limit: 0, Window: 3600, IPv6Prefix: 64})
	if err.Error() != "The referer limit must be at least 1, 0 given." {
		t.Fatal(err)
	}
}

// PHP RefererFilterTest: "starts the count of the client over when reset"
func TestRefererFilterStartsTheCountOfTheClientOverWhenReset(t *testing.T) {
	filter := newRefererFilter(t)
	for range 3 {
		inspect(t, filter, ip(t, "192.0.2.1"))
	}
	reset(t, filter, ip(t, "192.0.2.1"))
	for range 2 {
		if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
			t.Fatal("after reset")
		}
	}
	if got := inspect(t, filter, ip(t, "192.0.2.1")); got == nil || got.Action() != enums.ActionChallenge {
		t.Fatal("third")
	}
}

func newSessionLimit(t *testing.T, cfg filters.SessionLimitConfig) (*filters.SessionLimitFilter, *clock.Frozen) {
	c := clock.NewFrozenAt(1_728_000_000)
	filter, err := filters.NewSessionLimitFilter(storage.NewInMemoryCounterStore(c), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return filter, c
}

func online(t *testing.T, filter *filters.SessionLimitFilter, id string) *inspection.Verdict {
	return inspect(t, filter, session(t, "192.0.2.1", id))
}

// PHP SessionLimitFilterTest: "admits exactly the limit and queues the rest in order"
func TestSessionLimitFilterAdmitsExactlyTheLimitAndQueuesTheRestInOrder(t *testing.T) {
	filter, _ := newSessionLimit(t, filters.SessionLimitConfig{Limit: 2, Period: 300, IPv6Prefix: 64})
	if online(t, filter, "a") != nil || online(t, filter, "b") != nil {
		t.Fatal("early")
	}
	c, d := online(t, filter, "c"), online(t, filter, "d")
	if c.Action() != enums.ActionQueue || c.Reason() != enums.ReasonOnlineLimitReached || !reflect.DeepEqual(c.Context(), map[string]any{"position": 1, "limit": 2}) {
		t.Fatal(c.Context())
	}
	if position, _ := d.ContextValue("position"); position != 2 {
		t.Fatal(position)
	}
	// Admitted visitors stay admitted.
	if online(t, filter, "a") != nil {
		t.Fatal("a queued")
	}
}

// PHP SessionLimitFilterTest: "moves queued visitors up as online visitors leave"
func TestSessionLimitFilterMovesQueuedVisitorsUpAsOnlineVisitorsLeave(t *testing.T) {
	filter, c := newSessionLimit(t, filters.SessionLimitConfig{Limit: 2, Period: 300, IPv6Prefix: 64})
	online(t, filter, "a")
	c.Advance(100 * time.Second)
	online(t, filter, "b")
	online(t, filter, "c")
	// "a" has been idle for longer than the period; "b" and "c" are active.
	c.Advance(201 * time.Second)
	online(t, filter, "b")
	if online(t, filter, "c") != nil {
		t.Fatal("c still queued")
	}
}

// PHP SessionLimitFilterTest: "identifies visitors without a session by IP"
func TestSessionLimitFilterIdentifiesVisitorsWithoutASessionByIP(t *testing.T) {
	cfg := filters.DefaultSessionLimitConfig()
	cfg.Limit = 1
	filter, _ := newSessionLimit(t, cfg)
	for range 2 {
		if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
			t.Fatal("same address queued")
		}
	}
	if got := inspect(t, filter, ip(t, "192.0.2.2")); got == nil || got.Action() != enums.ActionQueue {
		t.Fatal("second address admitted")
	}
}

// PHP SessionLimitFilterTest: "counts an IPv6 /64 without a session as one visitor"
func TestSessionLimitFilterCountsAnIPv6Slash64WithoutASessionAsOneVisitor(t *testing.T) {
	cfg := filters.DefaultSessionLimitConfig()
	cfg.Limit = 1
	filter, _ := newSessionLimit(t, cfg)
	cfg.IPv6Prefix = 128
	perAddress, _ := newSessionLimit(t, cfg)
	if inspect(t, filter, ip(t, "2001:db8:1:2::a")) != nil || inspect(t, filter, ip(t, "2001:db8:1:2::b")) != nil {
		t.Fatal("same /64 queued")
	}
	if got := inspect(t, filter, ip(t, "2001:db8:1:3::a")); got == nil || got.Action() != enums.ActionQueue {
		t.Fatal("other /64 admitted")
	}
	if inspect(t, perAddress, ip(t, "2001:db8:1:2::a")) != nil {
		t.Fatal("per address first")
	}
	if got := inspect(t, perAddress, ip(t, "2001:db8:1:2::b")); got == nil || got.Action() != enums.ActionQueue {
		t.Fatal("per address second")
	}
}

// PHP SessionLimitFilterTest: "rejects a limit or period below one"
func TestSessionLimitFilterRejectsALimitOrPeriodBelowOne(t *testing.T) {
	for _, cfg := range []filters.SessionLimitConfig{{Limit: 0, Period: 300, IPv6Prefix: 64}, {Limit: 10, Period: 0, IPv6Prefix: 64}} {
		_, err := filters.NewSessionLimitFilter(storage.NewInMemoryCounterStore(nil), cfg)
		if !errors.Is(err, filters.ErrInvalidArgument) || err.Error() != "The online limit and period must be at least 1." {
			t.Errorf("%+v: %v", cfg, err)
		}
	}
}

// PHP SessionLimitFilterTest: "rejects an IPv6 prefix outside 1 to 128"
func TestSessionLimitFilterRejectsAnIPv6PrefixOutside1To128(t *testing.T) {
	cfg := filters.DefaultSessionLimitConfig()
	cfg.IPv6Prefix = 0
	if _, err := filters.NewSessionLimitFilter(storage.NewInMemoryCounterStore(nil), cfg); !errors.Is(err, filters.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

// Go: a failing counter store stops the filters with its error.
func TestSessionFiltersReturnTheStoreError(t *testing.T) {
	ctx := context.Background()
	flaky := func() *fakes.FlakyCounters {
		return &fakes.FlakyCounters{Inner: storage.NewInMemoryCounterStore(clock.NewFrozenAt(0)), FailAt: 1}
	}
	multi, _ := filters.NewMultiSessionFilter(flaky(), filters.DefaultMultiSessionConfig())
	if _, err := multi.Inspect(ctx, session(t, "192.0.2.1", "s")); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
	limit, _ := filters.NewSessionLimitFilter(flaky(), filters.DefaultSessionLimitConfig())
	if _, err := limit.Inspect(ctx, ip(t, "192.0.2.1")); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
	c := clock.NewFrozenAt(0)
	referer, _ := filters.NewRefererFilter(flaky(), c, filters.DefaultRefererConfig())
	if _, err := referer.Inspect(ctx, ip(t, "192.0.2.1")); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
}
