package storage

import (
	"context"
	"sync"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
)

const sweepEvery = 1000

type counter struct {
	value   int
	expires int64
}

// InMemoryCounterStore is a contracts.CounterStore that lives in the
// current process. It is safe for concurrent use.
//
// Good for tests and for a single server process: every request the
// process serves sees it. Several processes or servers need a shared store.
// Expired counters are dropped when read and swept every 1000 writes, so
// memory stays bounded by the number of active visitors.
type InMemoryCounterStore struct {
	clock    contracts.Clock
	mu       sync.Mutex
	counters map[string]counter
	pools    map[string][]PoolMember
	poolTTLs map[string]int
	writes   int
}

var _ contracts.CounterStore = (*InMemoryCounterStore)(nil)

// NewInMemoryCounterStore returns an empty store reading the time from c
// (clock.System when nil).
func NewInMemoryCounterStore(c contracts.Clock) *InMemoryCounterStore {
	if c == nil {
		c = clock.System{}
	}
	return &InMemoryCounterStore{
		clock:    c,
		counters: map[string]counter{},
		pools:    map[string][]PoolMember{},
		poolTTLs: map[string]int{},
	}
}

// Increment adds one to a counter and returns the new value.
func (s *InMemoryCounterStore) Increment(_ context.Context, key string, ttl int) (int, error) {
	if err := checkTTL(ttl); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.countWrite(now)
	c, ok := s.counters[key]
	if !ok || c.expires <= now {
		c = counter{expires: now + int64(ttl)}
	}
	c.value++
	s.counters[key] = c
	return c.value, nil
}

// Get returns the value of a counter, or zero when it is missing or
// expired.
func (s *InMemoryCounterStore) Get(_ context.Context, key string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.counters[key]
	if !ok {
		return 0, nil
	}
	if c.expires <= s.now() {
		delete(s.counters, key)
		return 0, nil
	}
	return c.value, nil
}

// Forget deletes a counter.
func (s *InMemoryCounterStore) Forget(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.counters, key)
	return nil
}

// Touch marks member as present in pool and returns its position.
func (s *InMemoryCounterStore) Touch(_ context.Context, pool, member string, ttl int) (int, error) {
	if err := checkTTL(ttl); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.countWrite(now)
	members, position := TouchPool(s.pools[pool], member, now, ttl)
	s.pools[pool] = members
	s.poolTTLs[pool] = ttl
	return position, nil
}

// ForgetPool removes every member of a pool.
func (s *InMemoryCounterStore) ForgetPool(_ context.Context, pool string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pools, pool)
	delete(s.poolTTLs, pool)
	return nil
}

func (s *InMemoryCounterStore) countWrite(now int64) {
	s.writes++
	if s.writes%sweepEvery == 0 {
		s.sweep(now)
	}
}

func (s *InMemoryCounterStore) sweep(now int64) {
	for key, c := range s.counters {
		if c.expires <= now {
			delete(s.counters, key)
		}
	}
	for pool, members := range s.pools {
		ttl := s.poolTTLs[pool]
		kept := members[:0]
		for _, m := range members {
			if now-m.Seen <= int64(ttl) {
				kept = append(kept, m)
			}
		}
		if len(kept) == 0 {
			delete(s.pools, pool)
			delete(s.poolTTLs, pool)
		} else {
			s.pools[pool] = kept
		}
	}
}

func (s *InMemoryCounterStore) now() int64 { return s.clock.Now().Unix() }

func checkTTL(ttl int) error {
	if ttl < 1 {
		return invalid("The TTL must be at least one second, %d given.", ttl)
	}
	return nil
}
