package cachestore_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/internal/storetest"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/cachestore"
)

type fixture struct {
	clock *clock.Frozen
	cache *fakes.ArrayCache
	store *cachestore.CounterStore
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{clock: clock.NewFrozenAt(storetest.Start), cache: fakes.NewArrayCache()}
	store, err := cachestore.NewCounterStore(f.cache, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	return f
}

// ArrayCache never expires entries, so the contract also proves the store
// checks expiry itself instead of trusting the cache to drop entries on
// time.
func TestCounterStoreContract(t *testing.T) {
	storetest.CounterStore(t, storage.ErrInvalidArgument, func(t *testing.T) (contracts.CounterStore, *clock.Frozen) {
		f := newFixture(t)
		return f.store, f.clock
	})
}

func TestUsesKeysEveryCacheAccepts(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if _, err := f.store.Increment(ctx, "shieldon:frequency:60:2001:db8::/64:{weird}@(key)", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Touch(ctx, strings.Repeat("p", 500), "member", 60); err != nil {
		t.Fatal(err)
	}
	valid := regexp.MustCompile(`^[A-Za-z0-9_.]+$`)
	for _, key := range f.cache.Keys {
		if len(key) > 64 || !valid.MatchString(key) {
			t.Errorf("key %q", key)
		}
	}
	if len(f.cache.Keys) != 2 {
		t.Errorf("keys = %v", f.cache.Keys)
	}
}

func TestKeepsPoolMembersAsHashesSoSessionIDsNeverReachTheCache(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if _, err := f.store.Touch(ctx, "online", "session-id-1234", 60); err != nil {
		t.Fatal(err)
	}
	for _, value := range f.cache.Values {
		if strings.Contains(string(value), "session-id-1234") {
			t.Errorf("value %s holds the session id", value)
		}
	}
	if got, _ := f.store.Touch(ctx, "online", "session-id-1234", 60); got != 1 {
		t.Errorf("position = %d", got)
	}
}

func TestGivesEachCounterTheRestOfItsWindowAsTheCacheTTL(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, _ = f.store.Increment(ctx, "a", 60)
	f.clock.Advance(45 * time.Second)
	_, _ = f.store.Increment(ctx, "a", 60)
	if got := f.cache.TTLList(); len(got) != 1 || got[0] != 15*time.Second {
		t.Errorf("ttls = %v", got)
	}
}

func TestTreatsACorruptEntryAsMissing(t *testing.T) {
	for _, garbage := range []string{"garbage", `[1]`, `[1.5,9999999999]`, `[1,"x"]`, `[1,9999999999] x`, `{"a":1}`} {
		f := newFixture(t)
		ctx := t.Context()
		_, _ = f.store.Increment(ctx, "a", 60)
		f.cache.Values[f.cache.Keys[0]] = []byte(garbage)
		if got, err := f.store.Get(ctx, "a"); got != 0 || err != nil {
			t.Errorf("%s: get = %d, %v", garbage, got, err)
		}
		if got, err := f.store.Increment(ctx, "a", 60); got != 1 || err != nil {
			t.Errorf("%s: increment = %d, %v", garbage, got, err)
		}
	}
}

func TestDropsCorruptPoolMembers(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, _ = f.store.Touch(ctx, "p", "alice", 60)
	key := f.cache.Keys[0]
	stored := string(f.cache.Values[key])
	f.cache.Values[key] = []byte(strings.TrimSuffix(stored, "]") + `,"x",[1,2],["bob","soon"],["carol",1.5]]`)
	if got, _ := f.store.Touch(ctx, "p", "dave", 60); got != 2 {
		t.Errorf("position = %d", got)
	}
	f.cache.Values[key] = []byte("garbage")
	if got, _ := f.store.Touch(ctx, "p", "dave", 60); got != 1 {
		t.Errorf("position after garbage = %d", got)
	}
}

func TestRejectsAPrefixThatCouldBreakCacheKeys(t *testing.T) {
	for _, prefix := range []string{"a:b", "a/b", "app\n", strings.Repeat("p", 17)} {
		_, err := cachestore.NewCounterStore(fakes.NewArrayCache(), nil, cachestore.WithPrefix(prefix))
		if !errors.Is(err, storage.ErrInvalidArgument) || err.Error() != `The cache key prefix must be up to 16 of [A-Za-z0-9_.], "`+prefix+`" given.` {
			t.Errorf("%q: %v", prefix, err)
		}
	}
	store, err := cachestore.NewCounterStore(fakes.NewArrayCache(), nil, cachestore.WithPrefix(""))
	if err != nil {
		t.Fatal(err)
	}
	// The system clock by default.
	if got, err := store.Increment(t.Context(), "a", 1); got != 1 || err != nil {
		t.Errorf("%d %v", got, err)
	}
}

// failingCache fails every call from the failAt-th on.
type failingCache struct {
	*fakes.ArrayCache
	calls, failAt int
}

var errCache = errors.New("cache down")

func (c *failingCache) fail() bool { c.calls++; return c.calls >= c.failAt }

func (c *failingCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if c.fail() {
		return nil, false, errCache
	}
	return c.ArrayCache.Get(ctx, key)
}

func (c *failingCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if c.fail() {
		return errCache
	}
	return c.ArrayCache.Set(ctx, key, value, ttl)
}

func (c *failingCache) Delete(ctx context.Context, key string) error {
	if c.fail() {
		return errCache
	}
	return c.ArrayCache.Delete(ctx, key)
}

func TestReturnsCacheErrors(t *testing.T) {
	calls := []func(context.Context, *cachestore.CounterStore) error{
		func(ctx context.Context, s *cachestore.CounterStore) error {
			_, err := s.Increment(ctx, "a", 1)
			return err
		},
		func(ctx context.Context, s *cachestore.CounterStore) error { _, err := s.Get(ctx, "a"); return err },
		func(ctx context.Context, s *cachestore.CounterStore) error { return s.Forget(ctx, "a") },
		func(ctx context.Context, s *cachestore.CounterStore) error {
			_, err := s.Touch(ctx, "p", "m", 1)
			return err
		},
		func(ctx context.Context, s *cachestore.CounterStore) error { return s.ForgetPool(ctx, "p") },
	}
	for i, call := range calls {
		for failAt := 1; failAt <= 2; failAt++ {
			cache := &failingCache{ArrayCache: fakes.NewArrayCache(), failAt: failAt}
			store, _ := cachestore.NewCounterStore(cache, clock.NewFrozenAt(1))
			if err := call(t.Context(), store); !errors.Is(err, errCache) && cache.calls >= failAt {
				t.Errorf("call %d failing at %d: %v", i, failAt, err)
			}
		}
	}
}

func TestStopsWaitingWhenTheContextIsDone(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// Hold the store's lock from another update.
	release := make(chan struct{})
	started := make(chan struct{})
	blocking := &blockingCache{ArrayCache: f.cache, started: started, release: release}
	store, _ := cachestore.NewCounterStore(blocking, f.clock)
	go func() { _, _ = store.Increment(context.Background(), "a", 10) }()
	<-started
	if _, err := store.Increment(ctx, "a", 10); !errors.Is(err, context.Canceled) {
		t.Errorf("increment: %v", err)
	}
	if _, err := store.Touch(ctx, "p", "m", 10); !errors.Is(err, context.Canceled) {
		t.Errorf("touch: %v", err)
	}
	close(release)
}

// blockingCache blocks its first Get until release is closed.
type blockingCache struct {
	*fakes.ArrayCache
	started, release chan struct{}
	once             bool
}

func (c *blockingCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if !c.once {
		c.once = true
		close(c.started)
		<-c.release
	}
	return c.ArrayCache.Get(ctx, key)
}
