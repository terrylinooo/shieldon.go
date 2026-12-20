package fakes

import (
	"context"
	"slices"
	"time"
)

// ArrayCache is a minimal contracts.Cache that records the TTLs it was
// given. Entries never expire on their own. Keys keeps the order the keys were first
// stored in, as a PHP array does.
type ArrayCache struct {
	Values map[string][]byte
	TTLs   map[string]time.Duration
	Keys   []string
}

// NewArrayCache returns an empty cache.
func NewArrayCache() *ArrayCache {
	return &ArrayCache{Values: map[string][]byte{}, TTLs: map[string]time.Duration{}}
}

// Get returns the stored value.
func (c *ArrayCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := c.Values[key]
	return v, ok, nil
}

// Set stores value and records ttl. Like PHP's fake, it stores whatever
// ttl it is given (even zero), so tests can see the TTL a caller passed.
func (c *ArrayCache) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	if _, ok := c.Values[key]; !ok {
		c.Keys = append(c.Keys, key)
	}
	c.Values[key] = value
	c.TTLs[key] = ttl
	return nil
}

// Delete removes key.
func (c *ArrayCache) Delete(_ context.Context, key string) error {
	if _, ok := c.Values[key]; ok {
		c.Keys = slices.DeleteFunc(c.Keys, func(k string) bool { return k == key })
	}
	delete(c.Values, key)
	delete(c.TTLs, key)
	return nil
}

// TTLList returns the recorded TTLs in key order (PHP array_values($ttls)).
func (c *ArrayCache) TTLList() []time.Duration {
	out := make([]time.Duration, len(c.Keys))
	for i, k := range c.Keys {
		out[i] = c.TTLs[k]
	}
	return out
}
