package settings

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// Settings are the settings in force: the static configuration with the
// stored settings (contracts.SettingsRepository) layered over it, typed
// and validated (PHP Settings).
//
// Every key of the schema holds a value of its type, whether it came from
// the static configuration (where an environment string such as "60" is
// read as 60) or from the store. Keys outside the schema are taken from
// the static configuration as they are. Stored keys the schema does not
// know, left by an older version or another app, are ignored.
//
// A stored value that fails its setting is refused with an error rather
// than skipped: actions.UpdateSettings never stores one, so it means the
// store was edited by hand, and falling back silently could weaken the
// firewall without anyone noticing.
//
// The configuration is nested: a map[string]any per level ("rules" ->
// "ip" -> "allow"). Settings are immutable.
type Settings struct {
	values map[string]any
	stored []string
	prefix string
}

// Resolve layers stored (settings by dotted key, as
// contracts.SettingsRepository.All returns them) over static (the nested
// static configuration). prefix is put before keys in error messages,
// such as "shieldon.". Neither map is modified.
//
// It returns an *InvalidSettingError when a value does not fit its
// setting, or the settings are not consistent (Schema.AssertConsistent).
func Resolve(static, stored map[string]any, schema *Schema, prefix string) (*Settings, error) {
	values := static
	var applied []string
	for _, setting := range schema.All() {
		key := setting.key
		name := ""
		if prefix != "" {
			name = prefix + key
		}
		if raw, ok := stored[key]; ok {
			if name != "" {
				name += " (stored)"
			}
			value, err := setting.NormalizeAs(raw, name)
			if err != nil {
				return nil, err
			}
			values = put(values, strings.Split(key, "."), value)
			applied = append(applied, key)
		} else if raw, ok := find(static, key); ok {
			value, err := setting.NormalizeAs(raw, name)
			if err != nil {
				return nil, err
			}
			values = put(values, strings.Split(key, "."), value)
		}
	}
	if values == nil {
		values = map[string]any{}
	}
	settings := &Settings{values: values, stored: applied, prefix: prefix}
	if err := schema.AssertConsistent(settings.Get); err != nil {
		return nil, err
	}
	return settings, nil
}

// Get returns a setting by dotted key, and false when it is not set. A
// map or slice it returns must not be modified.
func (s *Settings) Get(key string) (any, bool) { return find(s.values, key) }

// Section returns the settings under a dotted key, for example
// "filters.frequency": an empty map when there are none. It returns an
// error wrapping ErrInvalidArgument when the key holds something other
// than a map. The map must not be modified.
func (s *Settings) Section(key string) (map[string]any, error) {
	value, ok := s.Get(key)
	if !ok {
		return map[string]any{}, nil
	}
	section, ok := value.(map[string]any)
	if !ok {
		return nil, s.invalid(key, "an array")
	}
	return section, nil
}

// All returns every setting, nested. The map must not be modified.
func (s *Settings) All() map[string]any { return s.values }

// IsStored reports whether the value of a key comes from the store rather
// than the static configuration.
func (s *Settings) IsStored(key string) bool { return slices.Contains(s.stored, key) }

// Secret returns a credential (enums.SettingTypeSecret): the static value
// as it is, or the stored one opened by box, since actions.UpdateSettings
// stores it sealed. The zero Secret (IsZero) means it is not set.
//
// It returns an *UnreadableSecretError when the stored value cannot be
// opened, or there is no box to open it with, and an error wrapping
// ErrInvalidArgument when the key holds something other than a string.
// Another error of box is returned as it is.
func (s *Settings) Secret(ctx context.Context, key string, box SecretBox) (Secret, error) {
	value, _ := s.Get(key)
	if value == nil {
		return Secret{}, nil
	}
	str, ok := value.(string)
	if !ok {
		return Secret{}, s.invalid(key, "a string or null")
	}
	if !s.IsStored(key) {
		return NewSecret(str), nil
	}
	if box == nil {
		return Secret{}, noBox(key)
	}
	opened, err := box.Open(ctx, str)
	if err != nil {
		var unreadable *UnreadableSecretError
		if errors.As(err, &unreadable) {
			return Secret{}, unreadable.ForKey(key)
		}
		return Secret{}, err
	}
	return NewSecret(opened), nil
}

// NewSecret returns a Secret holding value.
func NewSecret(value string) Secret { return vault.New(value) }

// Bool returns a bool setting, or def when it is not set. It returns an
// error wrapping ErrInvalidArgument when the key holds something else.
func (s *Settings) Bool(key string, def bool) (bool, error) {
	value, ok := s.Get(key)
	if !ok {
		return def, nil
	}
	b, ok := value.(bool)
	if !ok {
		return false, s.invalid(key, "true or false")
	}
	return b, nil
}

// Int returns an integer setting, or def when it is not set. It returns
// an error wrapping ErrInvalidArgument when the key holds something else.
func (s *Settings) Int(key string, def int) (int, error) {
	value, ok := s.Get(key)
	if !ok {
		return def, nil
	}
	i, ok := value.(int)
	if !ok {
		return 0, s.invalid(key, "an integer")
	}
	return i, nil
}

// NullableInt returns an integer setting that may be null (nil), or def
// when it is not set. It returns an error wrapping ErrInvalidArgument when
// the key holds something else.
func (s *Settings) NullableInt(key string, def *int) (*int, error) {
	value, ok := s.Get(key)
	if !ok {
		return def, nil
	}
	if value == nil {
		return nil, nil
	}
	i, ok := value.(int)
	if !ok {
		return nil, s.invalid(key, "an integer or null")
	}
	return &i, nil
}

// Strings returns a list of strings, empty when it is not set. It returns
// an error wrapping ErrInvalidArgument when the key holds something else.
func (s *Settings) Strings(key string) ([]string, error) {
	value, ok := s.Get(key)
	if !ok {
		return []string{}, nil
	}
	items, ok := list(value)
	if !ok {
		return nil, s.invalid(key, "a list of strings")
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		str, ok := item.(string)
		if !ok {
			return nil, s.invalid(key, "a list of strings")
		}
		out = append(out, str)
	}
	return out, nil
}

// find returns the value under a dotted key of nested maps.
func find(values map[string]any, key string) (any, bool) {
	var current any = values
	for _, segment := range strings.Split(key, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		if current, ok = m[segment]; !ok {
			return nil, false
		}
	}
	return current, true
}

// put returns a copy of values with value under the segments; the maps on
// the way are copied, so values itself is not modified.
func put(values map[string]any, segments []string, value any) map[string]any {
	out := maps.Clone(values)
	if out == nil {
		out = map[string]any{}
	}
	if len(segments) == 1 {
		out[segments[0]] = value
		return out
	}
	inner, _ := out[segments[0]].(map[string]any)
	out[segments[0]] = put(inner, segments[1:], value)
	return out
}

func (s *Settings) invalid(key, expected string) error {
	if s.prefix == "" {
		return &argumentError{fmt.Sprintf(`Setting "%s" must be %s.`, key, expected)}
	}
	return &argumentError{fmt.Sprintf("%s%s must be %s.", s.prefix, key, expected)}
}
