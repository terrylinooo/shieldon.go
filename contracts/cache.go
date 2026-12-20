package contracts

import (
	"context"
	"time"
)

// Cache is a key-value cache (the PSR-16 CacheInterface in PHP), used by
// dns.CachedResolver and storage/cachestore. Values are opaque bytes; each
// user encodes its own. A cache may evict any entry at any time.
type Cache interface {
	// Get returns the value stored under key, and false when there is none
	// or it expired.
	Get(ctx context.Context, key string) ([]byte, bool, error)

	// Set stores value under key for ttl. As in PSR-16, a ttl of zero or
	// less means the item is already expired: the cache deletes key and
	// stores nothing. Core always passes a positive ttl.
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error

	// Delete removes key. Deleting a missing key is not an error.
	Delete(ctx context.Context, key string) error
}
