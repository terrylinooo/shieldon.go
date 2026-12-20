package dns

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

var _ contracts.HostnameResolver = (*CachedResolver)(nil)

type cachedFixture struct {
	inner    *fakes.Resolver
	cache    *fakes.ArrayCache
	resolver *CachedResolver
}

func newCachedFixture(t *testing.T) cachedFixture {
	t.Helper()
	inner := fakes.NewResolver(
		map[string]string{"192.0.2.1": "host.example.com"},
		map[string][]string{"host.example.com": {"192.0.2.1", "2001:db8::1"}},
	)
	cache := fakes.NewArrayCache()
	resolver, err := NewCachedResolver(inner, cache, WithTTL(600))
	if err != nil {
		t.Fatal(err)
	}
	return cachedFixture{inner, cache, resolver}
}

func TestAsksTheInnerResolverOncePerAddressAndHostname(t *testing.T) {
	f := newCachedFixture(t)
	ctx := context.Background()
	for range 3 {
		h, err := f.resolver.Hostname(ctx, "192.0.2.1")
		if h != "host.example.com" || err != nil {
			t.Fatalf("Hostname = %q, %v", h, err)
		}
		a, err := f.resolver.Addresses(ctx, "host.example.com")
		if !slices.Equal(a, []string{"192.0.2.1", "2001:db8::1"}) || err != nil {
			t.Fatalf("Addresses = %q, %v", a, err)
		}
	}
	if want := []string{"ptr 192.0.2.1", "addr host.example.com"}; !slices.Equal(f.inner.Lookups, want) {
		t.Errorf("lookups = %q, want %q", f.inner.Lookups, want)
	}
	for _, ttl := range f.cache.TTLList() {
		if ttl != 600*time.Second {
			t.Errorf("ttl = %v, want 600s", ttl)
		}
	}
}

func TestCachesNegativeAnswersToo(t *testing.T) {
	f := newCachedFixture(t)
	ctx := context.Background()
	_, _ = f.resolver.Hostname(ctx, "192.0.2.9")
	_, _ = f.resolver.Addresses(ctx, "nowhere.example.com")

	h, _ := f.resolver.Hostname(ctx, "192.0.2.9")
	a, _ := f.resolver.Addresses(ctx, "nowhere.example.com")
	if h != "" || a == nil || len(a) != 0 || len(f.inner.Lookups) != 2 {
		t.Errorf("got %q, %q after %d lookups", h, a, len(f.inner.Lookups))
	}
}

func TestKeepsNegativeAnswersForTheShorterNegativeTTL(t *testing.T) {
	f := newCachedFixture(t)
	ctx := context.Background()
	resolver, err := NewCachedResolver(f.inner, f.cache, WithTTL(600), WithNegativeTTL(30))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = resolver.Hostname(ctx, "192.0.2.1")
	_, _ = resolver.Hostname(ctx, "192.0.2.9")
	_, _ = resolver.Addresses(ctx, "nowhere.example.com")
	if got, want := f.cache.TTLList(), []time.Duration{600 * time.Second, 30 * time.Second, 30 * time.Second}; !slices.Equal(got, want) {
		t.Errorf("ttls = %v, want %v", got, want)
	}
}

func TestRejectsATTLBelowOneSecond(t *testing.T) {
	f := newCachedFixture(t)
	for _, c := range [][2]int{{0, 300}, {600, 0}} {
		_, err := NewCachedResolver(f.inner, f.cache, WithTTL(c[0]), WithNegativeTTL(c[1]))
		if !errors.Is(err, ErrInvalidTTL) || err.Error() != "DNS cache TTLs must be at least one second." {
			t.Errorf("TTLs %v: err = %v, want ErrInvalidTTL", c, err)
		}
	}
}

func TestUsesSafeKeysForIPv6Addresses(t *testing.T) {
	f := newCachedFixture(t)
	_, _ = f.resolver.Hostname(context.Background(), "2001:db8::1")
	safe := regexp.MustCompile(`^[A-Za-z0-9_.]+$`)
	for key := range f.cache.Values {
		if !safe.MatchString(key) {
			t.Errorf("key %q has unsafe characters", key)
		}
	}
	resolver, _ := NewCachedResolver(f.inner, f.cache, WithPrefix("x."))
	_, _ = resolver.Hostname(context.Background(), "192.0.2.1")
	if last := f.cache.Keys[len(f.cache.Keys)-1]; !regexp.MustCompile(`^x\.ptr\.[0-9a-f]{40}$`).MatchString(last) {
		t.Errorf("key = %q", last)
	}
}

func TestIgnoresCorruptCacheEntries(t *testing.T) {
	f := newCachedFixture(t)
	ctx := context.Background()
	_, _ = f.resolver.Addresses(ctx, "host.example.com")
	_, _ = f.resolver.Hostname(ctx, "192.0.2.1")
	// JSON null is not a string (PHP's is_string(null) is false), so it is a
	// miss for the PTR key too, not a cached negative answer.
	for corrupt, corruptPTR := range map[string]string{`{"a":1}`: `["not","a string"]`, `null`: `null`, `[1]`: `1`} {
		f.cache.Values[f.cache.Keys[0]] = []byte(corrupt)
		f.cache.Values[f.cache.Keys[1]] = []byte(corruptPTR)
		a, _ := f.resolver.Addresses(ctx, "host.example.com")
		h, _ := f.resolver.Hostname(ctx, "192.0.2.1")
		if !slices.Equal(a, []string{"192.0.2.1", "2001:db8::1"}) || h != "host.example.com" {
			t.Errorf("%s: got %q, %q", corrupt, a, h)
		}
	}
	if len(f.inner.Lookups) != 8 {
		t.Errorf("lookups = %d, want 8", len(f.inner.Lookups))
	}
}

// failingCache fails the operation named in fail.
type failingCache struct {
	*fakes.ArrayCache
	fail string
}

var errCache = errors.New("cache down")

func (c failingCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if c.fail == "get" {
		return nil, false, errCache
	}
	return c.ArrayCache.Get(ctx, key)
}

func (c failingCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if c.fail == "set" {
		return errCache
	}
	return c.ArrayCache.Set(ctx, key, value, ttl)
}

func TestReturnsCacheErrorsAndCachesNoResolverError(t *testing.T) {
	ctx := context.Background()
	inner := fakes.NewResolver(map[string]string{"192.0.2.1": "host.example.com"}, map[string][]string{"host.example.com": {"192.0.2.1"}})
	for _, op := range []string{"get", "set"} {
		r, _ := NewCachedResolver(inner, failingCache{fakes.NewArrayCache(), op})
		if h, err := r.Hostname(ctx, "192.0.2.1"); h != "" || !errors.Is(err, errCache) {
			t.Errorf("%s: Hostname = %q, %v", op, h, err)
		}
		if a, err := r.Addresses(ctx, "host.example.com"); len(a) != 0 || !errors.Is(err, errCache) {
			t.Errorf("%s: Addresses = %q, %v", op, a, err)
		}
	}

	cache := fakes.NewArrayCache()
	inner.Err = context.Canceled
	r, _ := NewCachedResolver(inner, cache)
	if _, err := r.Hostname(ctx, "192.0.2.1"); !errors.Is(err, context.Canceled) {
		t.Errorf("Hostname err = %v", err)
	}
	if _, err := r.Addresses(ctx, "host.example.com"); !errors.Is(err, context.Canceled) {
		t.Errorf("Addresses err = %v", err)
	}
	if len(cache.Values) != 0 {
		t.Errorf("an error was cached: %v", cache.Values)
	}
}

// nilResolver answers no addresses with a nil slice.
type nilResolver struct{}

func (nilResolver) Hostname(context.Context, string) (string, error)    { return "", nil }
func (nilResolver) Addresses(context.Context, string) ([]string, error) { return nil, nil }

func TestCachesANilAnswerAsAnEmptyList(t *testing.T) {
	cache := fakes.NewArrayCache()
	r, _ := NewCachedResolver(nilResolver{}, cache)
	a, err := r.Addresses(context.Background(), "host.example.com")
	if a == nil || len(a) != 0 || err != nil || string(cache.Values[cache.Keys[0]]) != "[]" {
		t.Errorf("Addresses = %#v, %v; cached %q", a, err, cache.Values)
	}
}
