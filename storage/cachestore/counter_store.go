// Package cachestore holds a contracts.CounterStore in any contracts.Cache
// (PHP Storage\SimpleCache).
package cachestore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
	"github.com/terrylinooo/shieldon.go/storage"
)

// DefaultPrefix starts every cache key unless WithPrefix says otherwise.
const DefaultPrefix = "shieldon."

var prefixPattern = regexp.MustCompile(`^[A-Za-z0-9_.]{0,16}$`)

// CounterStore is a contracts.CounterStore in any contracts.Cache (PHP
// SimpleCacheCounterStore).
//
// A cache has no atomic increment: each update is a read followed by a
// write, so requests racing on the same counter can lose a count. Use it
// where requests for one client rarely overlap, or when no better store is
// at hand; storage/sqlstore is atomic. Each store serializes its own
// updates, but two stores over the same cache do not serialize against
// each other: share one store per cache and prefix in a process.
//
// Only counters and pools live here. Rules, logs and settings must not be
// evicted, which a cache is free to do, so they have no cache store.
//
// Cache keys are the prefix, a kind and the first 40 hex digits of the
// SHA-256 of the Shieldon key, so they stay within [A-Za-z0-9_.] and 64
// bytes. Pool members are stored as SHA-256 hashes (storage.TouchPool), so
// session ids never reach the cache. Values are JSON: a counter is
// [value, expires], a pool a list of [member hash, last seen] in the order
// the members joined.
type CounterStore struct {
	cache  contracts.Cache
	clock  contracts.Clock
	prefix string
	mu     chan struct{}
}

var _ contracts.CounterStore = (*CounterStore)(nil)

// Option configures NewCounterStore.
type Option func(*CounterStore)

// WithPrefix sets the cache key prefix (default DefaultPrefix): up to 16 of
// [A-Za-z0-9_.].
func WithPrefix(prefix string) Option { return func(s *CounterStore) { s.prefix = prefix } }

// NewCounterStore returns a store in cache that reads the time from c
// (clock.System when nil). It returns an error wrapping
// storage.ErrInvalidArgument when the prefix is longer than 16 bytes or
// has characters other than [A-Za-z0-9_.].
func NewCounterStore(cache contracts.Cache, c contracts.Clock, opts ...Option) (*CounterStore, error) {
	if c == nil {
		c = clock.System{}
	}
	s := &CounterStore{cache: cache, clock: c, prefix: DefaultPrefix, mu: make(chan struct{}, 1)}
	for _, opt := range opts {
		opt(s)
	}
	if !prefixPattern.MatchString(s.prefix) {
		return nil, storeerr.Invalid(`The cache key prefix must be up to 16 of [A-Za-z0-9_.], "%s" given.`, s.prefix)
	}
	return s, nil
}

// lock serializes this store's read-modify-write cycles, giving up when
// ctx is done.
func (s *CounterStore) lock(ctx context.Context) error {
	select {
	case s.mu <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *CounterStore) unlock() { <-s.mu }

// Increment adds one to a counter and returns the new value.
func (s *CounterStore) Increment(ctx context.Context, key string, ttl int) (int, error) {
	if err := storeerr.CheckTTL(ttl); err != nil {
		return 0, err
	}
	if err := s.lock(ctx); err != nil {
		return 0, err
	}
	defer s.unlock()
	now := s.now()
	cacheKey := s.key("c", key)
	value, expires, live, err := s.counter(ctx, cacheKey, now)
	if err != nil {
		return 0, err
	}
	if !live {
		value, expires = 0, now+int64(ttl)
	}
	value++
	data, _ := json.Marshal([2]int64{int64(value), expires})
	if err := s.cache.Set(ctx, cacheKey, data, time.Duration(expires-now)*time.Second); err != nil {
		return 0, err
	}
	return value, nil
}

// Get returns the value of a counter, or zero when it is missing, expired
// or corrupt.
func (s *CounterStore) Get(ctx context.Context, key string) (int, error) {
	value, _, _, err := s.counter(ctx, s.key("c", key), s.now())
	return value, err
}

// Forget deletes a counter.
func (s *CounterStore) Forget(ctx context.Context, key string) error {
	return s.cache.Delete(ctx, s.key("c", key))
}

// Touch marks member as present in pool and returns its position.
func (s *CounterStore) Touch(ctx context.Context, pool, member string, ttl int) (int, error) {
	if err := storeerr.CheckTTL(ttl); err != nil {
		return 0, err
	}
	if err := s.lock(ctx); err != nil {
		return 0, err
	}
	defer s.unlock()
	now := s.now()
	cacheKey := s.key("p", pool)
	stored, _, err := s.cache.Get(ctx, cacheKey)
	if err != nil {
		return 0, err
	}
	members, position := storage.TouchPool(decodePool(stored), member, now, ttl)
	pairs := make([][2]any, len(members))
	for i, m := range members {
		pairs[i] = [2]any{m.ID, m.Seen}
	}
	data, _ := json.Marshal(pairs)
	// One second longer than a member's idle limit, so a member idle
	// exactly ttl is still found, as the contract says.
	if err := s.cache.Set(ctx, cacheKey, data, time.Duration(ttl+1)*time.Second); err != nil {
		return 0, err
	}
	return position, nil
}

// ForgetPool removes every member of a pool.
func (s *CounterStore) ForgetPool(ctx context.Context, pool string) error {
	return s.cache.Delete(ctx, s.key("p", pool))
}

// counter returns the live value and expiry of a counter, and false when
// it is missing, expired or corrupt. The expiry is checked here as well as
// by the cache, because a cache may round TTLs or keep entries a little
// longer.
func (s *CounterStore) counter(ctx context.Context, cacheKey string, now int64) (int, int64, bool, error) {
	stored, found, err := s.cache.Get(ctx, cacheKey)
	if err != nil || !found {
		return 0, 0, false, err
	}
	var pair [2]json.Number
	if decodeStrict(stored, &pair) != nil {
		return 0, 0, false, nil
	}
	value, err1 := strconv.Atoi(string(pair[0]))
	expires, err2 := strconv.ParseInt(string(pair[1]), 10, 64)
	if err1 != nil || err2 != nil || expires <= now {
		return 0, 0, false, nil
	}
	return value, expires, true, nil
}

// decodePool reads a stored pool; entries that are not a member hash and
// a timestamp (a corrupt cache entry) are dropped.
func decodePool(stored []byte) []storage.PoolMember {
	var pairs []json.RawMessage
	if decodeStrict(stored, &pairs) != nil {
		return nil
	}
	members := make([]storage.PoolMember, 0, len(pairs))
	for _, raw := range pairs {
		var pair [2]json.RawMessage
		var id string
		var seen json.Number
		if decodeStrict(raw, &pair) != nil || decodeStrict(pair[0], &id) != nil || decodeStrict(pair[1], &seen) != nil {
			continue
		}
		if at, err := strconv.ParseInt(string(seen), 10, 64); err == nil {
			members = append(members, storage.PoolMember{ID: id, Seen: at})
		}
	}
	return members
}

// decodeStrict decodes data into v, keeping numbers as json.Number and
// refusing trailing data. It does not check a list's length against an
// array: missing elements stay empty (and then fail to parse) and extra
// ones are dropped, as PHP ignores them.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errTrailing
	}
	return nil
}

var errTrailing = errors.New("cachestore: trailing data")

func (s *CounterStore) key(kind, name string) string {
	sum := sha256.Sum256([]byte(name))
	return s.prefix + kind + "." + hex.EncodeToString(sum[:])[:40]
}

func (s *CounterStore) now() int64 { return s.clock.Now().Unix() }
