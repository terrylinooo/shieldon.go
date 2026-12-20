package storage

import (
	"context"
	"sync"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// InMemorySettingsRepository is a contracts.SettingsRepository that lives
// in the current process. Meant for tests. Values are kept as JSON, like
// every other store, so they read back exactly as a database returns them.
// It is safe for concurrent use.
type InMemorySettingsRepository struct {
	mu     sync.Mutex
	values map[string]string
}

var _ contracts.SettingsRepository = (*InMemorySettingsRepository)(nil)

// NewInMemorySettingsRepository returns an empty repository.
func NewInMemorySettingsRepository() *InMemorySettingsRepository {
	return &InMemorySettingsRepository{values: map[string]string{}}
}

// All returns every stored setting.
func (r *InMemorySettingsRepository) All(_ context.Context) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := make(map[string]any, len(r.values))
	for key, data := range r.values {
		all[key] = DecodeSetting(data)
	}
	return all, nil
}

// Get returns one setting, and false when it is not stored.
func (r *InMemorySettingsRepository) Get(_ context.Context, key string) (any, bool, error) {
	if err := CheckSettingKey(key); err != nil {
		return nil, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	data, ok := r.values[key]
	if !ok {
		return nil, false, nil
	}
	return DecodeSetting(data), true, nil
}

// Put stores several settings at once, or none when one is not valid.
func (r *InMemorySettingsRepository) Put(_ context.Context, values map[string]any) error {
	encoded, err := EncodeSettings(values)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, setting := range encoded {
		r.values[setting.Key] = setting.JSON
	}
	return nil
}

// Forget removes settings, or none when one key is not valid.
func (r *InMemorySettingsRepository) Forget(_ context.Context, keys ...string) error {
	for _, key := range keys {
		if err := CheckSettingKey(key); err != nil {
			return err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, key := range keys {
		delete(r.values, key)
	}
	return nil
}
