package storetest

import (
	"math"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// SettingsRepository runs the SettingsRepository contract (PHP
// settingsRepositoryContract). Errors for an invalid key or value must
// wrap invalidArgument.
func SettingsRepository(t *testing.T, invalidArgument error, newRepo func(t *testing.T) contracts.SettingsRepository) {
	type found struct {
		Value any
		Found bool
	}
	get := func(t *testing.T, r contracts.SettingsRepository, key string) found {
		value, present, err := r.Get(t.Context(), key)
		ok(t, err)
		return found{value, present}
	}
	empty := map[string]any{}

	t.Run("starts empty", func(t *testing.T) {
		r := newRepo(t)
		want(t, "all", empty)(r.All(t.Context()))
		eq(t, "missing", get(t, r, "missing"), found{nil, false})
	})

	t.Run("reads every value back exactly as written", func(t *testing.T) {
		r := newRepo(t)
		values := map[string]any{
			"filters.frequency.per_minute": 60,
			"ratio":                        1.0,
			"half":                         0.5,
			"enabled":                      false,
			"nothing":                      nil,
			"name":                         `Shieldon 防火牆 "quoted" \ /slashes/`,
			"list":                         []any{"192.0.2.1", "2001:db8::/32"},
			"map":                          map[string]any{"nested": map[string]any{"deep": true, "count": 3}, "empty": []any{}},
		}
		ok(t, r.Put(t.Context(), values))
		for key, value := range values {
			eq(t, key, get(t, r, key), found{value, true})
		}
		want(t, "all", values)(r.All(t.Context()))
	})

	t.Run("tells a stored null from a missing key", func(t *testing.T) {
		r := newRepo(t)
		ok(t, r.Put(t.Context(), map[string]any{"nothing": nil}))
		eq(t, "nothing", get(t, r, "nothing"), found{nil, true})
		want(t, "all", map[string]any{"nothing": nil})(r.All(t.Context()))
	})

	t.Run("overwrites and sorts keys by byte order", func(t *testing.T) {
		r := newRepo(t)
		ok(t, r.Put(t.Context(), map[string]any{"b": 1, "B": 2, "a.b": 3, "a_b": 4}))
		ok(t, r.Put(t.Context(), map[string]any{"b": "changed"}))
		want(t, "all", map[string]any{"B": 2, "a.b": 3, "a_b": 4, "b": "changed"})(r.All(t.Context()))
	})

	t.Run("forgets keys", func(t *testing.T) {
		r := newRepo(t)
		ok(t, r.Put(t.Context(), map[string]any{"a": 1, "b": 2, "c": 3}))
		ok(t, r.Forget(t.Context(), "a", "c", "missing"))
		ok(t, r.Forget(t.Context()))
		want(t, "all", map[string]any{"b": 2})(r.All(t.Context()))
	})

	t.Run("accepts an empty put", func(t *testing.T) {
		r := newRepo(t)
		ok(t, r.Put(t.Context(), map[string]any{}))
		want(t, "all", empty)(r.All(t.Context()))
	})

	t.Run("rejects an invalid key", func(t *testing.T) {
		r := newRepo(t)
		for _, key := range []string{"", "1abc", "abc\n", "with space", "semi;colon", strings.Repeat("k", 192)} {
			_, _, err := r.Get(t.Context(), key)
			fails(t, "get "+key, err, invalidArgument)
		}
	})

	t.Run("forgets nothing when one key is invalid", func(t *testing.T) {
		r := newRepo(t)
		ok(t, r.Put(t.Context(), map[string]any{"ok": 1}))
		fails(t, "forget", r.Forget(t.Context(), "ok", "not ok"), invalidArgument)
		want(t, "all", map[string]any{"ok": 1})(r.All(t.Context()))
	})

	t.Run("writes nothing when one value is invalid", func(t *testing.T) {
		var deep any = "leaf"
		for range 33 {
			deep = []any{deep}
		}
		invalids := map[string]any{
			"an object":         struct{}{},
			"infinity":          math.Inf(1),
			"not a number":      math.NaN(),
			"invalid UTF-8":     "\xC3\x28",
			"a nested object":   map[string]any{"list": []any{struct{}{}}},
			"a resource":        make(chan int),
			"nested too deeply": deep,
		}
		for name, invalid := range invalids {
			r := newRepo(t)
			fails(t, name, r.Put(t.Context(), map[string]any{"valid": 1, "invalid": invalid}), invalidArgument)
			want(t, name, empty)(r.All(t.Context()))
		}
	})

	t.Run("writes nothing when one key is invalid", func(t *testing.T) {
		r := newRepo(t)
		fails(t, "put", r.Put(t.Context(), map[string]any{"valid": 1, "not valid": 2}), invalidArgument)
		want(t, "all", empty)(r.All(t.Context()))
	})
}
