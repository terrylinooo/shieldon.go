package fakes

import (
	"context"
	"errors"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// ErrFlaky is the error FlakyCounters returns.
var ErrFlaky = errors.New("fakes: the store failed")

// FlakyCounters is a CounterStore that passes calls to Inner and fails the
// FailAt-th call (1-based; 0 never fails) with ErrFlaky, so a test can
// reach the error path after each call of the code under test.
type FlakyCounters struct {
	Inner  contracts.CounterStore
	FailAt int
	Calls  int
}

var _ contracts.CounterStore = (*FlakyCounters)(nil)

func (s *FlakyCounters) fail() bool {
	s.Calls++
	return s.Calls == s.FailAt
}

// Increment passes the call on, or fails.
func (s *FlakyCounters) Increment(ctx context.Context, key string, ttl int) (int, error) {
	if s.fail() {
		return 0, ErrFlaky
	}
	return s.Inner.Increment(ctx, key, ttl)
}

// Get passes the call on, or fails.
func (s *FlakyCounters) Get(ctx context.Context, key string) (int, error) {
	if s.fail() {
		return 0, ErrFlaky
	}
	return s.Inner.Get(ctx, key)
}

// Forget passes the call on, or fails.
func (s *FlakyCounters) Forget(ctx context.Context, key string) error {
	if s.fail() {
		return ErrFlaky
	}
	return s.Inner.Forget(ctx, key)
}

// Touch passes the call on, or fails.
func (s *FlakyCounters) Touch(ctx context.Context, pool, member string, ttl int) (int, error) {
	if s.fail() {
		return 0, ErrFlaky
	}
	return s.Inner.Touch(ctx, pool, member, ttl)
}

// ForgetPool passes the call on, or fails.
func (s *FlakyCounters) ForgetPool(ctx context.Context, pool string) error {
	if s.fail() {
		return ErrFlaky
	}
	return s.Inner.ForgetPool(ctx, pool)
}
