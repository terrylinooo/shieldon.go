package settings_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// The cases below cover what the Go API adds to PHP's: typed errors,
// Go integer kinds, the accessors' error paths and AESGCMBox.

func TestNewSettingRefusesABadKeyOrType(t *testing.T) {
	if _, err := settings.NewSetting("1bad", enums.SettingTypeInt, settings.Bounds{}); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Errorf("bad key: %v", err)
	}
	_, err := settings.NewSetting("a.b", enums.SettingType("float"), settings.Bounds{})
	if !errors.Is(err, settings.ErrInvalidArgument) || err.Error() != `"float" is not a setting type.` {
		t.Errorf("bad type: %v", err)
	}
}

func TestSettingReportsItsBounds(t *testing.T) {
	low, high := int64(2), int64(9)
	s := setting(t, "a.b", enums.SettingTypeInt, settings.Bounds{Min: &low, Max: &high})
	if v, ok := s.Min(); v != 2 || !ok {
		t.Errorf("Min() = %d, %v", v, ok)
	}
	if v, ok := s.Max(); v != 9 || !ok {
		t.Errorf("Max() = %d, %v", v, ok)
	}
	if _, ok := setting(t, "a.b", enums.SettingTypeInt, settings.Bounds{}).Min(); ok {
		t.Error("Min() of an unbounded setting")
	}
}

func TestIntegersOfEveryGoKindAndTheirBounds(t *testing.T) {
	low, high := int64(0), int64(10)
	only := func(b settings.Bounds) settings.Setting { return setting(t, "a.b", enums.SettingTypeInt, b) }
	for _, in := range []any{int8(3), int16(3), int32(3), int64(3), uint(3), uint8(3), uint16(3), uint32(3), uint64(3), uintptr(3)} {
		if got, err := only(settings.Bounds{}).Normalize(in); got != 3 || err != nil {
			t.Errorf("%T: %v, %v", in, got, err)
		}
	}
	cases := []struct {
		bounds  settings.Bounds
		in      any
		message string
	}{
		{settings.Bounds{}, uint64(1 << 63), `Setting "a.b" must be an integer.`},
		{settings.Bounds{}, 1.0, `Setting "a.b" must be an integer.`},
		{settings.Bounds{}, "1e3", `Setting "a.b" must be an integer.`},
		{settings.Bounds{}, "1234567890123456789", `Setting "a.b" must be an integer.`},
		{settings.Bounds{Min: &low}, -1, `Setting "a.b" must be at least 0, -1 given.`},
		{settings.Bounds{Max: &high}, "11", `Setting "a.b" must be at most 10, 11 given.`},
	}
	for _, c := range cases {
		if _, err := only(c.bounds).Normalize(c.in); err == nil || err.Error() != c.message {
			t.Errorf("%#v: %v", c.in, err)
		}
	}
	if _, err := setting(t, "a.b", enums.SettingTypeNullableInt, settings.Bounds{}).Normalize("x"); err == nil || err.Error() != `Setting "a.b" must be an integer or null.` {
		t.Errorf("nullable: %v", err)
	}
	if got, err := setting(t, "a.b", enums.SettingTypeNullableInt, settings.Bounds{}).Normalize("7"); got != 7 || err != nil {
		t.Errorf("nullable 7: %v, %v", got, err)
	}
}

func TestBoolsReadAsPHPsBooleanFilterReadsThem(t *testing.T) {
	s := setting(t, "a.b", enums.SettingTypeBool, settings.Bounds{})
	for in, want := range map[any]bool{true: true, false: false, " YES\n": true, "Off": false, "": false, "\t": false} {
		if got, err := s.Normalize(in); got != want || err != nil {
			t.Errorf("%q: %v, %v", in, got, err)
		}
	}
	for _, in := range []any{"maybe", 1, nil, "\x00on"} {
		if _, err := s.Normalize(in); err == nil || err.Error() != `Setting "a.b" must be true or false.` {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestStringsAndNamesCheckTheirPatternAndSize(t *testing.T) {
	s := setting(t, "a.b", enums.SettingTypeString, settings.Bounds{Pattern: settings.MatchFunc(func(s string) bool { return s == "ok" })})
	if _, err := s.Normalize("no"); err == nil || err.Error() != `Setting "a.b" does not accept "no".` {
		t.Errorf("pattern: %v", err)
	}
	if got, _ := setting(t, "a.b", enums.SettingTypeNullableString, settings.Bounds{}).Normalize("x"); got != "x" {
		t.Errorf("nullable string: %v", got)
	}
	names := setting(t, "a.b", enums.SettingTypeNames, settings.Bounds{})
	for _, in := range []any{strings.Repeat(",", settings.MaxItems), []any{strings.Repeat("n", 2049)}, true} {
		if _, err := names.Normalize(in); err == nil || !strings.Contains(err.Error(), "must be a list of names") {
			t.Errorf("names: %v", err)
		}
	}
	if _, err := setting(t, "a.b", enums.SettingTypeStrings, settings.Bounds{}).Normalize(make([]string, settings.MaxItems+1)); err == nil {
		t.Error("too many strings")
	}
	if got, err := setting(t, "a.b", enums.SettingTypeStrings, settings.Bounds{}).Normalize([2]string{"a", "b"}); err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("array: %v, %v", got, err)
	}
	if _, err := setting(t, "a.b", enums.SettingTypeIPRanges, settings.Bounds{}).Normalize("1.2.3.4"); err == nil {
		t.Error("a string is not a list of ranges")
	}
}

func TestABadRangeNamesTheSettingAndWrapsTheCause(t *testing.T) {
	_, err := setting(t, "a.b", enums.SettingTypeIPRanges, settings.Bounds{}).NormalizeAs([]any{"nope"}, "app.a.b")
	var invalid *settings.InvalidSettingError
	if !errors.As(err, &invalid) || invalid.Key != "a.b" || !errors.Is(err, ipnet.ErrInvalidRange) || !errors.Is(err, settings.ErrInvalidSetting) {
		t.Fatalf("err = %v", err)
	}
	if !strings.HasPrefix(err.Error(), "app.a.b: ") {
		t.Errorf("message = %q", err.Error())
	}
}

func TestNewInvalidSettingIsKeyedAndWrapsTheSentinels(t *testing.T) {
	err := settings.NewInvalidSetting("No such driver.", "captcha.driver")
	if err.Error() != "No such driver." || err.Key != "captcha.driver" || !errors.Is(err, settings.ErrInvalidSetting) || !errors.Is(err, settings.ErrInvalidArgument) {
		t.Errorf("err = %#v", err)
	}
}

func TestErrorsNameTheSettingWithThePrefix(t *testing.T) {
	schema := settings.DefaultSchema()
	_, err := settings.Resolve(map[string]any{"filters": map[string]any{"cookie": map[string]any{"limit": 0}}}, nil, schema, "shieldon.")
	if err == nil || err.Error() != "shieldon.filters.cookie.limit must be at least 1, 0 given." {
		t.Errorf("static: %v", err)
	}
	_, err = settings.Resolve(nil, map[string]any{"filters.cookie.limit": 0}, schema, "shieldon.")
	if err == nil || err.Error() != "shieldon.filters.cookie.limit (stored) must be at least 1, 0 given." {
		t.Errorf("stored: %v", err)
	}
	s, err := settings.Resolve(map[string]any{"custom": 1, "filters": "flat"}, nil, schema, "shieldon.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Bool("custom", false); err == nil || err.Error() != "shieldon.custom must be true or false." {
		t.Errorf("Bool: %v", err)
	}
	if _, err := s.Section("custom"); err == nil || err.Error() != "shieldon.custom must be an array." {
		t.Errorf("Section: %v", err)
	}
	if _, ok := s.Get("filters.cookie"); ok {
		t.Error("found a key below a string")
	}
}

func TestTheAccessorsReadDefaultsAndRefuseOtherTypes(t *testing.T) {
	s := resolve(t, map[string]any{"text": "x", "none": nil, "count": 3, "list": []string{"a"}}, nil, settings.DefaultSchema())
	if b, err := s.Bool("missing", true); !b || err != nil {
		t.Errorf("Bool default: %v, %v", b, err)
	}
	if _, err := s.Int("text", 0); err == nil {
		t.Error("Int of a string")
	}
	if v, err := s.Int("count", 0); v != 3 || err != nil {
		t.Errorf("Int: %v, %v", v, err)
	}
	def := 4
	if v, err := s.NullableInt("missing", &def); v != &def || err != nil {
		t.Errorf("NullableInt default: %v, %v", v, err)
	}
	if v, err := s.NullableInt("none", &def); v != nil || err != nil {
		t.Errorf("NullableInt null: %v, %v", v, err)
	}
	if _, err := s.NullableInt("text", nil); err == nil || err.Error() != `Setting "text" must be an integer or null.` {
		t.Errorf("NullableInt text: %v", err)
	}
	if v, err := s.Strings("missing"); len(v) != 0 || v == nil || err != nil {
		t.Errorf("Strings default: %#v, %v", v, err)
	}
	if v, err := s.Strings("list"); len(v) != 1 || err != nil {
		t.Errorf("Strings: %v, %v", v, err)
	}
	if section, err := s.Section("missing"); len(section) != 0 || err != nil {
		t.Errorf("Section default: %v, %v", section, err)
	}
	if all := s.All(); all["count"] != 3 {
		t.Errorf("All() = %v", all)
	}
	if empty := resolve(t, nil, nil, settings.NewSchema(nil, nil)); len(empty.All()) != 0 || empty.All() == nil {
		t.Errorf("empty All() = %#v", empty.All())
	}
}

type failingBox struct{ settings.SecretBox }

func (failingBox) Open(context.Context, string) (string, error) { return "", fmt.Errorf("kms down") }

func TestASecretBoxFailureOtherThanUnreadableIsReturnedAsItIs(t *testing.T) {
	s := resolve(t, nil, map[string]any{"edge.providers.aws.secret_access_key": "x"}, settings.DefaultSchema())
	if _, err := s.Secret(t.Context(), "edge.providers.aws.secret_access_key", failingBox{}); err == nil || err.Error() != "kms down" {
		t.Errorf("err = %v", err)
	}
}

func TestUnreadableSecretWithoutAKeyOrCause(t *testing.T) {
	cause := errors.New("cipher: message authentication failed")
	err := settings.SealedElsewhere("", cause)
	if !strings.HasPrefix(err.Error(), "A stored secret was stored encrypted") || !errors.Is(err, cause) {
		t.Errorf("err = %v", err)
	}
	if keyed := err.ForKey("a.b"); keyed.Key != "a.b" || !errors.Is(keyed, cause) {
		t.Errorf("ForKey = %v", keyed)
	}
}

func TestAESGCMBoxSealsWithAFreshNonceAndOpensOnlyItsOwn(t *testing.T) {
	ctx := t.Context()
	if _, err := settings.NewAESGCMBox(make([]byte, 16)); !errors.Is(err, settings.ErrInvalidArgument) || err.Error() != "An AES-GCM secret box needs a key of 32 bytes." {
		t.Fatalf("short key: %v", err)
	}
	key := []byte(strings.Repeat("k", 32))
	box, err := settings.NewAESGCMBox(key)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := box.Seal(ctx, "token")
	b, _ := box.Seal(ctx, "token")
	if a == b || !strings.HasPrefix(a, "aesgcm1:") || strings.Contains(a, "token") {
		t.Errorf("sealed %q and %q", a, b)
	}
	if opened, err := box.Open(ctx, a); opened != "token" || err != nil {
		t.Errorf("Open = %q, %v", opened, err)
	}
	other, _ := settings.NewAESGCMBox([]byte(strings.Repeat("o", 32)))
	for _, sealed := range []string{"token", "aesgcm1:!!", "aesgcm1:AAAA", a[:len(a)-2] + "AA"} {
		if _, err := box.Open(ctx, sealed); !errors.Is(err, settings.ErrUnreadableSecret) {
			t.Errorf("Open(%q) = %v", sealed, err)
		}
	}
	if _, err := other.Open(ctx, a); !errors.Is(err, settings.ErrUnreadableSecret) {
		t.Errorf("another key opened it: %v", err)
	}
}
