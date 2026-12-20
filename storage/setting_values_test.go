package storage_test

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/storage"
)

func encodeOne(t *testing.T, value any) string {
	t.Helper()
	encoded, err := storage.EncodeSettings(map[string]any{"k": value})
	if err != nil {
		t.Fatal(err)
	}
	return encoded[0].JSON
}

// The JSON is what PHP's json_encode(JSON_PRESERVE_ZERO_FRACTION |
// JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) writes (checked against
// PHP 8.4), so a store shared with the PHP version reads the same.
func TestEncodesSettingsAsPHPDoes(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, "null"},
		{true, "true"},
		{int8(-3), "-3"},
		{uint16(7), "7"},
		{1.0, "1.0"},
		{0.5, "0.5"},
		{math.Copysign(0, -1), "-0.0"},
		{0.0, "0.0"},
		{1e15, "1000000000000000.0"},
		{1e16, "10000000000000000.0"},
		{1e17, "1.0e+17"},
		{1.5e17, "1.5e+17"},
		{123456789012345678.0, "1.2345678901234568e+17"},
		{1e25, "1.0e+25"},
		{0.0001, "0.0001"},
		{0.00001, "1.0e-5"},
		{1.5e-7, "1.5e-7"},
		{-2.5, "-2.5"},
		{0.30000000000000004, "0.30000000000000004"},
		{5e-324, "5.0e-324"},
		{float32(100), "100.0"},
		{"a\x01\x7f\u2028\u2029/<é\"\\\t\b\f\n\r", `"a\u0001` + "\x7f" + `\u2028\u2029/<é\"\\\t\b\f\n\r"`},
		{[]string{"a", "b"}, `["a","b"]`},
		{[2]int{1, 2}, `[1,2]`},
		{[]any{}, `[]`},
		{map[string]any{"b": 1, "a": []any{nil}}, `{"a":[null],"b":1}`},
		{map[string]int{}, `{}`},
	}
	for _, c := range cases {
		if got := encodeOne(t, c.value); got != c.want {
			t.Errorf("%#v -> %s, want %s", c.value, got, c.want)
		}
	}
}

func TestRefusesSettingsPHPCannotStore(t *testing.T) {
	type key string
	cases := []struct {
		value any
		want  string
	}{
		{math.Inf(-1), `Setting "k" must be a finite number.`},
		{"\xC3\x28", `Setting "k" cannot be stored: Malformed UTF-8 characters, possibly incorrectly encoded.`},
		{map[string]any{"\xFF": 1}, `Setting "k" cannot be stored: Malformed UTF-8 characters, possibly incorrectly encoded.`},
		{struct{}{}, `Setting "k" must be null, a scalar or an array, struct {} given.`},
		{map[int]any{1: 1}, `Setting "k" must be null, a scalar or an array, map[int]interface {} given.`},
		{new(int), `Setting "k" must be null, a scalar or an array, *int given.`},
		{map[key]any{"x": func() {}}, `Setting "k" must be null, a scalar or an array, func() given.`},
	}
	for _, c := range cases {
		_, err := storage.EncodeSettings(map[string]any{"k": c.value})
		if !errors.Is(err, storage.ErrInvalidArgument) || err.Error() != c.want {
			t.Errorf("%#v: %v", c.value, err)
		}
	}
	var deep any = "leaf"
	for range 33 {
		deep = []any{deep}
	}
	if _, err := storage.EncodeSettings(map[string]any{"k": deep}); err == nil || err.Error() != `Setting "k" is nested too deeply.` {
		t.Errorf("deep: %v", err)
	}
	if _, err := storage.EncodeSettings(map[string]any{"1bad": 1}); err == nil || err.Error() != `A setting key must be a letter followed by up to 190 of [A-Za-z0-9_.-], "1bad" given.` {
		t.Errorf("key: %v", err)
	}
	if err := storage.CheckSettingKey("a" + strings.Repeat("b", 190)); err != nil {
		t.Error(err)
	}
}

func TestDecodesSettingsAsPHPDoes(t *testing.T) {
	nested := func(n int) string { return strings.Repeat("[", n) + "1" + strings.Repeat("]", n) }
	var deep32 any = 1
	for range 32 {
		deep32 = []any{deep32}
	}
	cases := []struct {
		data string
		want any
	}{
		{"60", 60},
		{"1.0", 1.0},
		{"-0", 0},
		{"1e400", math.Inf(1)},
		{"99999999999999999999", 1e20},
		{`{"a":{"b":[1,"x",null,true]}}`, map[string]any{"a": map[string]any{"b": []any{1, "x", nil, true}}}},
		{`{"cut off`, nil},
		{"1 2", nil},
		{nested(32), deep32},
		{nested(33), nil},
		{`{"a":` + nested(32) + `}`, nil},
		{strings.Repeat("[", 32) + "{}" + strings.Repeat("]", 32), nil},
	}
	for _, c := range cases {
		if got := storage.DecodeSetting(c.data); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s -> %#v, want %#v", c.data, got, c.want)
		}
	}
}
