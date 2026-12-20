// Package storeerr holds the invalid-argument error every store of the
// module returns, so storage and its sibling packages (storage/cachestore,
// storage/sqlstore) share one sentinel without exporting a printf-style
// error constructor from storage. storage re-exports the sentinel as
// storage.ErrInvalidArgument.
package storeerr

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is storage.ErrInvalidArgument (PHP
// InvalidArgumentException).
var ErrInvalidArgument = errors.New("storage: invalid argument")

type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

// Invalid returns an error wrapping ErrInvalidArgument with the message
// format gives.
func Invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}

// CheckTTL returns an error wrapping ErrInvalidArgument when a counter
// store is given a TTL below one second.
func CheckTTL(ttl int) error {
	if ttl < 1 {
		return Invalid("The TTL must be at least one second, %d given.", ttl)
	}
	return nil
}

// ZeroEntry returns the error a log repository returns for the zero
// logs.Entry, which logs.NewEntry never returns (PHP cannot build one).
func ZeroEntry() error { return Invalid("A log entry must be built with logs.NewEntry.") }

// ZeroRule returns the error a rule repository returns for the zero
// rules.Rule, which rules.NewRule never returns (PHP cannot build one).
func ZeroRule() error { return Invalid("A rule must be built with rules.NewRule.") }
