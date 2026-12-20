// Package storage holds the in-memory stores Shieldon ships (PHP Storage)
// and the helpers a store of its own (Redis, a framework cache, ...) needs
// to keep PHP's semantics: the pool arithmetic of CounterStore.Touch
// (TouchPool) and the encoding of settings (EncodeSettings, DecodeSetting,
// CheckSettingKey). They are exported for that reason only. The SQL stores
// are in storage/sqlstore, the counter store over any contracts.Cache in
// storage/cachestore, and a file-backed contracts.Cache in
// storage/filecache.
package storage

import "github.com/terrylinooo/shieldon.go/internal/storeerr"

// ErrInvalidArgument is wrapped by every error the stores of this module
// (storage, storage/cachestore, storage/sqlstore) return for a value that
// does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = storeerr.ErrInvalidArgument

func invalid(format string, args ...any) error { return storeerr.Invalid(format, args...) }
