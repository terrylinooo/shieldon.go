package settings

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/storage"
)

const (
	// MaxString is the longest string a setting takes, in bytes.
	MaxString = 2048
	// MaxItems is the most items a list setting takes.
	MaxItems = 10_000
	// MaxSecret is the longest credential, in bytes: a service account's
	// JSON key is a few kilobytes.
	MaxSecret = 65_536
)

// Matcher checks a string setting (PHP: a regular expression every string
// must match). A *regexp.Regexp is one; MatchFunc makes one of a func.
type Matcher interface {
	MatchString(s string) bool
}

// MatchFunc is a Matcher made of a func.
type MatchFunc func(s string) bool

// MatchString calls f.
func (f MatchFunc) MatchString(s string) bool { return f(s) }

// Bounds are a setting's optional limits.
type Bounds struct {
	// Min and Max bound an integer (nil for none).
	Min, Max *int64
	// Pattern checks every string, when not nil.
	Pattern Matcher
	// Choices are the only strings allowed, when not empty; an admin
	// panel offers them as options.
	Choices []string
}

// Setting is one editable setting: its key, its type and its bounds (PHP
// Setting).
//
// Normalize turns a value from any source (a config file, an environment
// string, a form, the store) into the typed value, or refuses it, so a
// wrong value fails where it is entered instead of weakening the firewall.
// The typed values are: bool; int; nil or int (NullableInt); string; nil
// or string (NullableString, Secret); []string (Strings, IPRanges, Names).
type Setting struct {
	key     string
	typ     enums.SettingType
	min     *int64
	max     *int64
	pattern Matcher
	choices []string
}

// NewSetting returns a setting. It returns an error wrapping
// storage.ErrInvalidArgument when key is not a valid setting key
// (storage.CheckSettingKey), and one wrapping ErrInvalidArgument when the
// type is not an enums.SettingType.
func NewSetting(key string, typ enums.SettingType, bounds Bounds) (Setting, error) {
	if err := storage.CheckSettingKey(key); err != nil {
		return Setting{}, err
	}
	if _, ok := enums.ParseSettingType(string(typ)); !ok {
		return Setting{}, &argumentError{fmt.Sprintf(`"%s" is not a setting type.`, typ)}
	}
	return define(key, typ, bounds), nil
}

// define builds a setting whose key and type are known to be valid.
func define(key string, typ enums.SettingType, bounds Bounds) Setting {
	return Setting{key: key, typ: typ, min: bounds.Min, max: bounds.Max, pattern: bounds.Pattern, choices: slices.Clone(bounds.Choices)}
}

// Key returns the dotted key, such as "filters.cookie.limit".
func (s Setting) Key() string { return s.key }

// Type returns the type.
func (s Setting) Type() enums.SettingType { return s.typ }

// Min returns the smallest integer allowed, and false when there is none.
func (s Setting) Min() (int64, bool) { return deref(s.min) }

// Max returns the largest integer allowed, and false when there is none.
func (s Setting) Max() (int64, bool) { return deref(s.max) }

// Choices returns the only strings allowed (empty when any string is).
func (s Setting) Choices() []string { return slices.Clone(s.choices) }

func deref(p *int64) (int64, bool) {
	if p == nil {
		return 0, false
	}
	return *p, true
}

// Normalize returns the typed value. Error messages name the setting
// `Setting "<key>"`. It returns an *InvalidSettingError when the value
// does not fit the setting.
func (s Setting) Normalize(value any) (any, error) { return s.NormalizeAs(value, "") }

// NormalizeAs is Normalize with the setting named name in error messages,
// such as "shieldon.filters.cookie.limit" ("" for the default).
func (s Setting) NormalizeAs(value any, name string) (any, error) {
	n := normalizer{s, name}
	switch s.typ {
	case enums.SettingTypeBool:
		return n.bool(value)
	case enums.SettingTypeInt:
		return n.int(value)
	case enums.SettingTypeNullableInt:
		if value == nil {
			return nil, nil
		}
		return n.int(value)
	case enums.SettingTypeString:
		return n.string(value)
	case enums.SettingTypeNullableString:
		if value == nil || value == "" {
			return nil, nil
		}
		return n.string(value)
	case enums.SettingTypeStrings:
		return n.strings(value)
	case enums.SettingTypeIPRanges:
		return n.ipRanges(value)
	case enums.SettingTypeNames:
		return n.names(value)
	default:
		return n.secret(value)
	}
}

type normalizer struct {
	Setting
	label string
}

var intSyntax = regexp.MustCompile(`^-?[0-9]{1,18}$`)

func (n normalizer) bool(value any) (any, error) {
	if s, ok := value.(string); ok {
		value = nil
		switch phpstr.Lower(strings.Trim(s, " \t\r\v\n")) {
		case "1", "true", "on", "yes":
			value = true
		case "0", "false", "off", "no", "":
			value = false
		}
	}
	if b, ok := value.(bool); ok {
		return b, nil
	}
	return nil, n.invalid("true or false")
}

func (n normalizer) int(value any) (any, error) {
	if s, ok := value.(string); ok && intSyntax.MatchString(s) {
		if i, err := strconv.Atoi(s); err == nil {
			value = i
		}
	}
	i, ok := asInt(value)
	if !ok {
		if n.typ == enums.SettingTypeNullableInt {
			return nil, n.invalid("an integer or null")
		}
		return nil, n.invalid("an integer")
	}
	if (n.min != nil && int64(i) < *n.min) || (n.max != nil && int64(i) > *n.max) {
		return nil, invalidSetting(n.key, nil, "%s must be %s, %d given.", n.name(), n.bounds(), i)
	}
	return i, nil
}

// asInt reads a Go integer of any size that fits an int. Floats are not
// integers, as in PHP.
func asInt(value any) (int, bool) {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i := v.Int()
		return int(i), int64(int(i)) == i
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := v.Uint()
		return int(u), u <= math.MaxInt64 && uint64(int(u)) == u
	}
	return 0, false
}

func (n normalizer) string(value any) (string, error) {
	s, ok := value.(string)
	if !ok || len(s) > MaxString {
		return "", n.invalid(fmt.Sprintf("a string of at most %d bytes", MaxString))
	}
	if (n.pattern != nil && !n.pattern.MatchString(s)) || (len(n.choices) > 0 && !slices.Contains(n.choices, s)) {
		return "", invalidSetting(n.key, nil, `%s does not accept "%s".`, n.name(), s)
	}
	return s, nil
}

func (n normalizer) strings(value any) ([]string, error) {
	items, ok := list(value)
	if !ok || len(items) > MaxItems {
		return nil, n.invalid("a list of strings")
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, err := n.string(item)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// list reads a list: a []any (as a store decodes it) or a slice of any
// other element type (a []string from Go code). A map is never a list.
func list(value any) ([]any, bool) {
	if items, ok := value.([]any); ok {
		return items, true
	}
	v := reflect.ValueOf(value)
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, false
	}
	items := make([]any, v.Len())
	for i := range items {
		items[i] = v.Index(i).Interface()
	}
	return items, true
}

func (n normalizer) ipRanges(value any) (any, error) {
	ranges, err := n.strings(value)
	if err != nil {
		return nil, err
	}
	for _, r := range ranges {
		if _, err := ipnet.ParseRange(r); err != nil {
			return nil, invalidSetting(n.key, err, "%s: %s", n.name(), err.Error())
		}
	}
	return ranges, nil
}

func (n normalizer) names(value any) (any, error) {
	var items []any
	switch v := value.(type) {
	case nil:
	case string:
		for _, part := range strings.Split(v, ",") {
			items = append(items, part)
		}
	default:
		var ok bool
		if items, ok = list(value); !ok {
			return nil, n.invalid("a list of names, or names separated by commas")
		}
	}
	if len(items) > MaxItems {
		return nil, n.invalid("a list of names, or names separated by commas")
	}
	names := []string{}
	for _, item := range items {
		name, ok := item.(string)
		if !ok || len(name) > MaxString {
			return nil, n.invalid("a list of names, or names separated by commas")
		}
		name = phpstr.Lower(phpstr.Trim(name))
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(n.choices) > 0 {
		var unknown []string
		for _, name := range names {
			if !slices.Contains(n.choices, name) {
				unknown = append(unknown, name)
			}
		}
		if len(unknown) > 0 {
			return nil, invalidSetting(n.key, nil, `%s does not accept "%s".`, n.name(), strings.Join(unknown, `", "`))
		}
	}
	return names, nil
}

// secret never quotes the value in its message: it is a credential.
func (n normalizer) secret(value any) (any, error) {
	if value == nil || value == "" {
		return nil, nil
	}
	s, ok := value.(string)
	if !ok || len(s) > MaxSecret {
		return nil, n.invalid(fmt.Sprintf("a string of at most %d bytes, or null", MaxSecret))
	}
	return s, nil
}

func (n normalizer) bounds() string {
	switch {
	case n.min != nil && n.max != nil:
		return fmt.Sprintf("between %d and %d", *n.min, *n.max)
	case n.min != nil:
		return fmt.Sprintf("at least %d", *n.min)
	default:
		return fmt.Sprintf("at most %d", *n.max)
	}
}

func (n normalizer) name() string {
	if n.label != "" {
		return n.label
	}
	return fmt.Sprintf(`Setting "%s"`, n.key)
}

func (n normalizer) invalid(expected string) *InvalidSettingError {
	return invalidSetting(n.key, nil, "%s must be %s.", n.name(), expected)
}
