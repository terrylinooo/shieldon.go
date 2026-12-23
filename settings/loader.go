package settings

import (
	"context"
	"maps"
	"slices"
	"strings"
)

// Store is where a Loader reads the stored settings from: a
// contracts.SettingsRepository.
type Store interface {
	All(ctx context.Context) (map[string]any, error)
}

// Loader reads the settings in force: the stored ones over the defaults
// (PHP SettingsLoader). It reads the store on every Load and keeps
// nothing, so a change stored by any process is in force at the next
// Load. A Loader is safe for concurrent use when its store is.
type Loader struct {
	store    Store
	defaults map[string]any
	schema   *Schema
}

// NewLoader returns a loader of the settings stored in store over
// defaults (by dotted key, "bans.temporary_seconds"), checked against
// schema (nil: DefaultSchema()).
func NewLoader(store Store, defaults map[string]any, schema *Schema) *Loader {
	if schema == nil {
		schema = DefaultSchema()
	}
	return &Loader{store: store, defaults: Nest(defaults), schema: schema}
}

// Load returns the settings in force. It returns the store's error, or
// Resolve's for a stored value that does not fit.
func (l *Loader) Load(ctx context.Context) (*Settings, error) {
	stored, err := l.store.All(ctx)
	if err != nil {
		return nil, err
	}
	return Resolve(l.defaults, stored, l.schema, "")
}

// Store returns the store the loader reads.
func (l *Loader) Store() Store { return l.store }

// Schema returns the schema the loader checks the settings against.
func (l *Loader) Schema() *Schema { return l.schema }

// Defaults returns the settings as the defaults give them, none stored.
func (l *Loader) Defaults() (*Settings, error) {
	return Resolve(l.defaults, nil, l.schema, "")
}

// Nest turns settings by dotted key into the nested configuration Resolve
// layers the stored ones over.
func Nest(flat map[string]any) map[string]any {
	nested := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(flat)) {
		level := nested
		parts := strings.Split(key, ".")
		for _, part := range parts[:len(parts)-1] {
			next, ok := level[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				level[part] = next
			}
			level = next
		}
		level[parts[len(parts)-1]] = flat[key]
	}
	return nested
}
