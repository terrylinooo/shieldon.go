package actions

import (
	"context"
	"maps"
	"slices"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/settings"
)

// CheckFunc is called with the settings that would be in force and the
// keys changed (sorted, stored keys first, then forgotten ones), before
// anything is written; it returns an error to refuse them, such as a
// *settings.InvalidSettingError from settings.NewInvalidSetting.
type CheckFunc func(ctx context.Context, next *settings.Settings, changed []string) error

// UpdateSettingsConfig is what UpdateSettings works with besides the store
// and the schema. Every field is optional.
type UpdateSettingsConfig struct {
	// Static is the static configuration the stored settings are layered
	// over, nested.
	Static map[string]any
	// Events gets events.SettingsUpdated after a change is written.
	Events contracts.EventDispatcher
	// Check sees a change before it is written, and may refuse it.
	Check CheckFunc
	// Secrets seals the credentials (enums.SettingTypeSecret); without it
	// a credential is refused.
	Secrets settings.SecretBox
}

// UpdateSettings is an administrator changing settings at run time (PHP
// UpdateSettings; the panel's settings page).
//
// Only keys of the schema are accepted, each normalized to its type, and
// the result is resolved over the static configuration before anything is
// written, so a value that would break the firewall on the next request (a
// range typed wrong, escalation windows the wrong way round) is refused
// here instead. What only the application can tell, such as whether the
// CAPTCHA driver named exists and has its keys, is left to Check.
// Forgetting a key brings its static value back.
//
// A credential (enums.SettingTypeSecret) is stored sealed by Secrets,
// never in clear: without a SecretBox it is refused. The settings returned
// and given to Check hold it sealed too; settings.Settings.Secret opens
// it.
type UpdateSettings struct {
	store  contracts.SettingsRepository
	schema *settings.Schema
	config UpdateSettingsConfig
}

// NewUpdateSettings returns the action.
func NewUpdateSettings(store contracts.SettingsRepository, schema *settings.Schema, config UpdateSettingsConfig) *UpdateSettings {
	return &UpdateSettings{store: store, schema: schema, config: config}
}

// Update stores values (by dotted key) and forgets the keys in forget,
// then returns the settings now in force. With neither, it writes nothing
// and returns the settings in force.
//
// It returns a *settings.InvalidSettingError (naming the setting at fault
// when there is one) when a key is not editable, a value does not fit, a
// key is both stored and forgotten, or the result is inconsistent; the
// error of Check when it refuses the change; and the store's error. Keys
// are checked in sorted order. Nothing is written when it fails before
// the store is reached.
func (a *UpdateSettings) Update(ctx context.Context, values map[string]any, forget []string) (*settings.Settings, error) {
	keys := slices.Sorted(maps.Keys(values))
	normalized := make(map[string]any, len(keys))
	for _, key := range keys {
		setting, err := a.schema.Setting(key)
		if err != nil {
			return nil, err
		}
		value, err := setting.Normalize(values[key])
		if err != nil {
			return nil, err
		}
		if secret, ok := value.(string); ok && setting.Type() == enums.SettingTypeSecret {
			if value, err = a.seal(ctx, key, secret); err != nil {
				return nil, err
			}
		}
		normalized[key] = value
	}
	for _, key := range forget {
		if _, err := a.schema.Setting(key); err != nil {
			return nil, err
		}
		if _, ok := normalized[key]; ok {
			return nil, settings.NewInvalidSetting(`Setting "`+key+`" cannot be both stored and forgotten.`, key)
		}
	}

	stored, err := a.store.All(ctx)
	if err != nil {
		return nil, err
	}
	next := maps.Clone(stored)
	if next == nil {
		next = map[string]any{}
	}
	maps.Copy(next, normalized)
	for _, key := range forget {
		delete(next, key)
	}
	resolved, err := settings.Resolve(a.config.Static, next, a.schema, "")
	if err != nil {
		return nil, err
	}
	if len(normalized) == 0 && len(forget) == 0 {
		return resolved, nil
	}

	if a.config.Check != nil {
		changed := slices.Clone(keys)
		for _, key := range forget {
			if !slices.Contains(changed, key) {
				changed = append(changed, key)
			}
		}
		if err := a.config.Check(ctx, resolved, changed); err != nil {
			return nil, err
		}
	}
	if len(normalized) > 0 {
		if err := a.store.Put(ctx, normalized); err != nil {
			return nil, err
		}
	}
	if len(forget) > 0 {
		if err := a.store.Forget(ctx, forget...); err != nil {
			return nil, err
		}
	}
	return resolved, dispatch(ctx, a.config.Events, &events.SettingsUpdated{Stored: keys, Forgotten: slices.Clone(forget)})
}

func (a *UpdateSettings) seal(ctx context.Context, key, secret string) (string, error) {
	if a.config.Secrets == nil {
		return "", settings.NewInvalidSetting(`Setting "`+key+`" is a secret and is stored only encrypted, which needs a SecretBox.`, key)
	}
	return a.config.Secrets.Seal(ctx, secret)
}
