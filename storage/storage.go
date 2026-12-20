// Package storage holds the stores Shieldon ships (PHP Storage). Stage 2
// of the port brings the in-memory counter store and rule repository, with
// Paging and Pool, which the detection stages' tests run on; the other
// stores, the SQL ones (storage/sqlstore) and the cache one
// (storage/cachestore) come with stage 4.
package storage

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("storage: invalid argument")

type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}
