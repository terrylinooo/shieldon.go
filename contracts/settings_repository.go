package contracts

import "context"

// SettingsRepository holds the settings edited at run time, for example in
// the admin panel. They are layered over the static configuration.
//
// Keys are a letter followed by up to 190 of [A-Za-z0-9_.-], for example
// "filters.frequency.per_minute". Values are nil, booleans, integers,
// floats, strings or slices and maps of those; a value reads back exactly as
// it was written. Storing nil keeps the key with a nil value, which is not
// the same as forgetting it. An invalid key or value is an error.
type SettingsRepository interface {
	// All returns every stored setting (callers sort the keys when order
	// matters; PHP returns them sorted by key).
	All(ctx context.Context) (map[string]any, error)

	// Get returns one setting, and false when the key is not stored.
	Get(ctx context.Context, key string) (any, bool, error)

	// Put stores several settings at once: either all of them are written
	// or, when one fails, none.
	Put(ctx context.Context, values map[string]any) error

	// Forget removes settings. Forgetting a key that is not stored is not an
	// error.
	Forget(ctx context.Context, keys ...string) error
}
