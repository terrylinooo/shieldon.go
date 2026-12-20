package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
)

// The sweep cases of tests/Core/Storage/InMemoryCounterStoreTest.php,
// which look inside the store.

func TestSweepsExpiredCountersAndIdlePoolMembersToBoundMemory(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_700_000_000)
	s := NewInMemoryCounterStore(c)
	_, _ = s.Touch(ctx, "idle-pool", "someone", 5)
	for i := range 998 {
		_, _ = s.Increment(ctx, fmt.Sprintf("key%d", i), 5)
	}
	c.Advance(10 * time.Second)
	_, _ = s.Increment(ctx, "trigger", 5) // the 1000th write (touch + 998 + this) sweeps

	if _, ok := s.counters["trigger"]; len(s.counters) != 1 || !ok {
		t.Errorf("counters = %v", s.counters)
	}
	if len(s.pools) != 0 {
		t.Errorf("pools = %v", s.pools)
	}
}

func TestKeepsThePoolMembersThatAreStillActiveWhenItSweeps(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_700_000_000)
	s := NewInMemoryCounterStore(c)
	_, _ = s.Touch(ctx, "pool", "old", 60)
	c.Advance(30 * time.Second)
	_, _ = s.Touch(ctx, "pool", "recent", 60)
	for i := range 997 {
		_, _ = s.Increment(ctx, fmt.Sprintf("key%d", i), 5)
	}
	c.Advance(40 * time.Second)
	_, _ = s.Increment(ctx, "trigger", 5) // the 1000th write sweeps

	sum := sha256.Sum256([]byte("recent"))
	if members := s.pools["pool"]; len(s.pools) != 1 || len(members) != 1 || members[0].ID != hex.EncodeToString(sum[:]) {
		t.Errorf("pools = %v", s.pools)
	}
	if got, _ := s.Touch(ctx, "pool", "recent", 60); got != 1 {
		t.Errorf("position = %d", got)
	}
}
