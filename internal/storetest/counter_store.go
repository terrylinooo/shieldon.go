package storetest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
)

// CounterStore runs the CounterStore contract (PHP counterStoreContract).
// Errors for a TTL below one second must wrap invalidArgument.
func CounterStore(t *testing.T, invalidArgument error, newStore func(t *testing.T) (contracts.CounterStore, *clock.Frozen)) {
	t.Run("counts up from zero", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		want(t, "get a", 0)(s.Get(ctx, "a"))
		want(t, "increment a", 1)(s.Increment(ctx, "a", 10))
		want(t, "increment a", 2)(s.Increment(ctx, "a", 10))
		want(t, "get a", 2)(s.Get(ctx, "a"))
		want(t, "get b", 0)(s.Get(ctx, "b"))
	})

	t.Run("keeps counters apart", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		v4, v6 := "shieldon:frequency:60:192.0.2.1:1", "shieldon:frequency:60:2001:db8::/64:1"
		must[int](t)(s.Increment(ctx, v4, 10))
		must[int](t)(s.Increment(ctx, v6, 10))
		must[int](t)(s.Increment(ctx, v6, 10))
		want(t, "v4", 1)(s.Get(ctx, v4))
		want(t, "v6", 2)(s.Get(ctx, v6))
	})

	t.Run("keeps long keys apart", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		long := strings.Repeat("k", 300)
		must[int](t)(s.Increment(ctx, long+"a", 10))
		must[int](t)(s.Increment(ctx, long+"b", 10))
		must[int](t)(s.Increment(ctx, long+"b", 10))
		want(t, "a", 1)(s.Get(ctx, long+"a"))
		want(t, "b", 2)(s.Get(ctx, long+"b"))
	})

	t.Run("expires a counter ttl seconds after it was created, not after its last hit", func(t *testing.T) {
		s, c := newStore(t)
		ctx := t.Context()
		must[int](t)(s.Increment(ctx, "a", 10))
		advance(c, 9)
		must[int](t)(s.Increment(ctx, "a", 10))
		want(t, "after 9s", 2)(s.Get(ctx, "a"))
		advance(c, 1)
		want(t, "after 10s", 0)(s.Get(ctx, "a"))
		want(t, "increment", 1)(s.Increment(ctx, "a", 10))
		want(t, "get", 1)(s.Get(ctx, "a"))
	})

	t.Run("forgets a counter", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		must[int](t)(s.Increment(ctx, "a", 10))
		ok(t, s.Forget(ctx, "a"))
		ok(t, s.Forget(ctx, "missing"))
		want(t, "get", 0)(s.Get(ctx, "a"))
		want(t, "increment", 1)(s.Increment(ctx, "a", 10))
	})

	t.Run("rejects a ttl below one second", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		_, err := s.Increment(ctx, "a", 0)
		fails(t, "increment", err, invalidArgument)
		_, err = s.Touch(ctx, "p", "a", 0)
		fails(t, "touch", err, invalidArgument)
	})

	t.Run("orders pool members by arrival and keeps their place while active", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		want(t, "alice", 1)(s.Touch(ctx, "p", "alice", 60))
		want(t, "bob", 2)(s.Touch(ctx, "p", "bob", 60))
		want(t, "carol", 3)(s.Touch(ctx, "p", "carol", 60))
		want(t, "alice again", 1)(s.Touch(ctx, "p", "alice", 60))
		want(t, "bob again", 2)(s.Touch(ctx, "p", "bob", 60))
		want(t, "carol elsewhere", 1)(s.Touch(ctx, "other", "carol", 60))
	})

	t.Run("drops members that were idle longer than the ttl and moves the rest up", func(t *testing.T) {
		s, c := newStore(t)
		ctx := t.Context()
		must[int](t)(s.Touch(ctx, "p", "alice", 60))
		advance(c, 30)
		must[int](t)(s.Touch(ctx, "p", "bob", 60))
		advance(c, 31)
		want(t, "bob", 1)(s.Touch(ctx, "p", "bob", 60))
		want(t, "alice", 2)(s.Touch(ctx, "p", "alice", 60))
		want(t, "bob again", 1)(s.Touch(ctx, "p", "bob", 60))
	})

	t.Run("keeps a member that was idle exactly the ttl", func(t *testing.T) {
		s, c := newStore(t)
		ctx := t.Context()
		must[int](t)(s.Touch(ctx, "p", "alice", 60))
		must[int](t)(s.Touch(ctx, "p", "bob", 60))
		advance(c, 60)
		want(t, "bob", 2)(s.Touch(ctx, "p", "bob", 60))
	})

	t.Run("handles numeric and arbitrary member names", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		odd := "a:b/c d\x00é{}"
		want(t, "123", 1)(s.Touch(ctx, "p", "123", 60))
		want(t, "odd", 2)(s.Touch(ctx, "p", odd, 60))
		want(t, "456", 3)(s.Touch(ctx, "p", "456", 60))
		want(t, "123 again", 1)(s.Touch(ctx, "p", "123", 60))
		want(t, "odd again", 2)(s.Touch(ctx, "p", odd, 60))
	})

	t.Run("forgets a whole pool and leaves the others", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		must[int](t)(s.Touch(ctx, "p", "alice", 60))
		must[int](t)(s.Touch(ctx, "p", "bob", 60))
		must[int](t)(s.Touch(ctx, "other", "carol", 60))
		ok(t, s.ForgetPool(ctx, "p"))
		ok(t, s.ForgetPool(ctx, "missing"))
		want(t, "bob", 1)(s.Touch(ctx, "p", "bob", 60))
		want(t, "alice", 2)(s.Touch(ctx, "p", "alice", 60))
		want(t, "dave", 2)(s.Touch(ctx, "other", "dave", 60))
	})

	t.Run("backs AlertThrottle: one first alert per window, one summary", func(t *testing.T) {
		s, c := newStore(t)
		ctx := t.Context()
		cfg := alerts.DefaultThrottleConfig()
		cfg.Window = 600
		worker := must[*alerts.Throttle](t)(alerts.NewThrottle(s, c, cfg))
		other := must[*alerts.Throttle](t)(alerts.NewThrottle(s, c, cfg))
		escalated := enums.AlertKindBanEscalated

		eq(t, "worker's first", must[alerts.ThrottleDecision](t)(worker.Hit(ctx, escalated)).Send, true)
		eq(t, "other's first", must[alerts.ThrottleDecision](t)(other.Hit(ctx, escalated)).Send, false)
		eq(t, "worker's second", must[alerts.ThrottleDecision](t)(worker.Hit(ctx, escalated)).Send, false)
		eq(t, "due in the window", len(must[[]alerts.Suppressed](t)(other.Due(ctx, []enums.AlertKind{escalated}))), 0)

		advance(c, 600)
		due := must[[]alerts.Suppressed](t)(other.Due(ctx, []enums.AlertKind{escalated, enums.AlertKindTemporaryBan}))
		held := []string{}
		for _, summary := range due {
			held = append(held, fmt.Sprintf("%s %d", summary.Kind(), summary.Count()))
		}
		eq(t, "due after the window", held, []string{"ban_escalated 2"})
		eq(t, "due again", len(must[[]alerts.Suppressed](t)(worker.Due(ctx, []enums.AlertKind{escalated}))), 0)

		next := must[alerts.ThrottleDecision](t)(worker.Hit(ctx, escalated))
		eq(t, "next send", next.Send, true)
		eq(t, "next summary", next.Summary == nil, true)
		eq(t, "other's next", must[alerts.ThrottleDecision](t)(other.Hit(ctx, escalated)).Send, false)
	})

	t.Run("forgets a pool with a long name", func(t *testing.T) {
		s, _ := newStore(t)
		ctx := t.Context()
		long := strings.Repeat("p", 300)
		must[int](t)(s.Touch(ctx, long, "alice", 60))
		ok(t, s.ForgetPool(ctx, long))
		want(t, "bob", 1)(s.Touch(ctx, long, "bob", 60))
	})
}
