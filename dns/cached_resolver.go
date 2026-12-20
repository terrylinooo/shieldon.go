package dns

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// ErrInvalidTTL is wrapped by the error NewCachedResolver returns for a TTL
// below one second.
var ErrInvalidTTL = errors.New("dns: TTL below one second")

// invalidTTLError carries PHP's message.
type invalidTTLError struct{}

func (invalidTTLError) Error() string { return "DNS cache TTLs must be at least one second." }

func (invalidTTLError) Unwrap() error { return ErrInvalidTTL }

// CachedResolver caches another resolver's answers in a Cache.
//
// Negative answers are cached too, so a flood of requests from addresses
// without PTR records does not turn into a flood of DNS queries. They are
// kept for the negative TTL only: a failed lookup (a timeout) is reported
// the same way as a missing record, and a real crawler should not be locked
// out for the full TTL by one timeout. An error from the inner resolver
// (a done ctx) is not cached.
//
// Cache keys are hashes, which keeps them to [A-Za-z0-9_.]. They are per
// address, so the cache alone does not stop a client that rotates
// addresses; the trusted bot rule rations its lookups itself.
type CachedResolver struct {
	resolver    contracts.HostnameResolver
	cache       contracts.Cache
	ttl         int
	negativeTTL int
	prefix      string
}

// CachedResolverOption changes a CachedResolver setting from its default.
type CachedResolverOption func(*CachedResolver)

// WithTTL sets how long answers are kept, in seconds (default 3600).
func WithTTL(seconds int) CachedResolverOption {
	return func(r *CachedResolver) { r.ttl = seconds }
}

// WithNegativeTTL sets how long "no record" answers are kept, in seconds
// (default 300).
func WithNegativeTTL(seconds int) CachedResolverOption {
	return func(r *CachedResolver) { r.negativeTTL = seconds }
}

// WithPrefix sets the cache key prefix (default "shieldon.dns.").
func WithPrefix(prefix string) CachedResolverOption {
	return func(r *CachedResolver) { r.prefix = prefix }
}

// NewCachedResolver wraps resolver with cache. It returns an error wrapping
// ErrInvalidTTL when a TTL is below one second.
func NewCachedResolver(resolver contracts.HostnameResolver, cache contracts.Cache, opts ...CachedResolverOption) (*CachedResolver, error) {
	r := &CachedResolver{resolver: resolver, cache: cache, ttl: 3600, negativeTTL: 300, prefix: "shieldon.dns."}
	for _, opt := range opts {
		opt(r)
	}
	if r.ttl < 1 || r.negativeTTL < 1 {
		return nil, invalidTTLError{}
	}
	return r, nil
}

func (r *CachedResolver) key(kind, name string) string {
	sum := sha256.Sum256([]byte(name))
	return r.prefix + kind + "." + hex.EncodeToString(sum[:])[:40]
}

func (r *CachedResolver) lifetime(negative bool) time.Duration {
	if negative {
		return time.Duration(r.negativeTTL) * time.Second
	}
	return time.Duration(r.ttl) * time.Second
}

// Hostname returns the cached PTR hostname of ip, asking the inner resolver
// on a miss. An entry that is not a JSON string is a miss; a cache error is
// returned as is.
func (r *CachedResolver) Hostname(ctx context.Context, ip string) (string, error) {
	key := r.key("ptr", ip)
	data, found, err := r.cache.Get(ctx, key)
	if err != nil {
		return "", err
	}
	// Decode into a pointer: JSON null leaves it nil, and only a JSON
	// string is a hit (PHP checks is_string()).
	var cached *string
	if found && json.Unmarshal(data, &cached) == nil && cached != nil {
		return *cached, nil
	}
	hostname, err := r.resolver.Hostname(ctx, ip)
	if err != nil {
		return "", err
	}
	encoded, _ := json.Marshal(hostname)
	if err := r.cache.Set(ctx, key, encoded, r.lifetime(hostname == "")); err != nil {
		return "", err
	}
	return hostname, nil
}

// Addresses returns the cached addresses of hostname, asking the inner
// resolver on a miss. A corrupt entry is a miss; a cache error is returned
// as is.
func (r *CachedResolver) Addresses(ctx context.Context, hostname string) ([]string, error) {
	key := r.key("addr", ipnet.NormalizeHostname(hostname))
	data, found, err := r.cache.Get(ctx, key)
	if err != nil {
		return []string{}, err
	}
	var cached []string
	if found && json.Unmarshal(data, &cached) == nil && cached != nil {
		return cached, nil
	}
	addresses, err := r.resolver.Addresses(ctx, hostname)
	if err != nil {
		return []string{}, err
	}
	if addresses == nil {
		addresses = []string{}
	}
	encoded, _ := json.Marshal(addresses)
	if err := r.cache.Set(ctx, key, encoded, r.lifetime(len(addresses) == 0)); err != nil {
		return []string{}, err
	}
	return addresses, nil
}
