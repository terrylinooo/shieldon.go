// Package storetest holds the store contracts of tests/Contracts in PHP:
// one suite per interface, run by the tests of every implementation
// (storage, storage/sqlstore, storage/cachestore). Each suite takes a
// constructor that returns a fresh, empty store (and the frozen clock it
// reads, at 1 700 000 000) for every case.
//
// The suites check through the helpers below, so they hold no branches of
// their own that a passing run would leave uncovered.
package storetest

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
)

// Start is the Unix time the suites' clocks start at.
const Start = 1_700_000_000

// at returns Start plus offset seconds.
func at(offset int64) time.Time { return clock.At(Start + offset) }

// advance moves c by seconds.
func advance(c *clock.Frozen, seconds int64) { c.Advance(time.Duration(seconds) * time.Second) }

// eq reports got and want differing.
func eq[V any](t testing.TB, what string, got, want V) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

// want returns a check of a call's result: no error, and want as value.
// Use it as want(t, "what", 2)(store.Get(ctx, "a")).
func want[V any](t testing.TB, what string, w V) func(V, error) {
	return func(got V, err error) {
		t.Helper()
		ok(t, err)
		eq(t, what, got, w)
	}
}

// must returns a check that a call did not fail, passing its value on.
// Use it as must[int](t)(store.Increment(ctx, "a", 10)).
func must[V any](t testing.TB) func(V, error) V {
	return func(v V, err error) V {
		t.Helper()
		ok(t, err)
		return v
	}
}

// ok stops the case on an error.
func ok(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// fails reports err not wrapping target.
func fails(t testing.TB, what string, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("%s: error %v, want one wrapping %v", what, err, target)
	}
}
