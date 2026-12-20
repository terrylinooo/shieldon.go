package sqlstore

import (
	"context"
	"database/sql"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/storage"
)

// SettingsRepository is a contracts.SettingsRepository in a SQL database,
// one row per key, values as JSON (PHP PdoSettingsRepository).
type SettingsRepository struct{ db *Database }

var _ contracts.SettingsRepository = (*SettingsRepository)(nil)

// NewSettingsRepository returns a repository in db.
func NewSettingsRepository(db *Database) *SettingsRepository { return &SettingsRepository{db: db} }

func (r *SettingsRepository) table() string { return r.db.table("settings") }

type settingRow struct{ name, value string }

// All returns every stored setting; a value that is not valid JSON reads
// as nil.
func (r *SettingsRepository) All(ctx context.Context) (map[string]any, error) {
	rows, err := r.db.Query(ctx, "SELECT name, value FROM "+r.table())
	if err != nil {
		return nil, err
	}
	stored, err := collect(rows, func(rows *sql.Rows) (settingRow, error) {
		var row settingRow
		return row, rows.Scan(&row.name, &row.value)
	})
	if err != nil {
		return nil, err
	}
	all := make(map[string]any, len(stored))
	for _, row := range stored {
		all[row.name] = storage.DecodeSetting(row.value)
	}
	return all, nil
}

// Get returns one setting, and false when it is not stored.
func (r *SettingsRepository) Get(ctx context.Context, key string) (any, bool, error) {
	if err := storage.CheckSettingKey(key); err != nil {
		return nil, false, err
	}
	rows, err := r.db.Query(ctx, "SELECT value FROM "+r.table()+" WHERE name = ?", key)
	if err != nil {
		return nil, false, err
	}
	values, err := collect(rows, func(rows *sql.Rows) (string, error) {
		var v string
		return v, rows.Scan(&v)
	})
	if err != nil || len(values) == 0 {
		return nil, false, err
	}
	return storage.DecodeSetting(values[0]), true, nil
}

// Put stores several settings in one transaction, or none when one is not
// valid.
func (r *SettingsRepository) Put(ctx context.Context, values map[string]any) error {
	encoded, err := storage.EncodeSettings(values)
	if err != nil || len(encoded) == 0 {
		return err
	}
	upsert := r.db.dialect.Upsert(r.table(), []string{"name", "value"}, []string{"name"}, []string{"value"})
	return r.db.Atomically(ctx, func(tx *Database) error {
		for _, setting := range encoded {
			if _, err := tx.Exec(ctx, upsert, setting.Key, setting.JSON); err != nil {
				return err
			}
		}
		return nil
	})
}

// Forget removes settings, or none when one key is not valid.
func (r *SettingsRepository) Forget(ctx context.Context, keys ...string) error {
	args := make([]any, len(keys))
	for i, key := range keys {
		if err := storage.CheckSettingKey(key); err != nil {
			return err
		}
		args[i] = key
	}
	if len(keys) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, "DELETE FROM "+r.table()+" WHERE name IN ("+marks(len(keys))+")", args...)
	return err
}
