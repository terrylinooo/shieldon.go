// Package filters holds the behaviour filters of the inspection pipeline
// (PHP Inspection\Filters): stages that count requests per client over
// time in a contracts.CounterStore and challenge or queue those over a
// limit.
//
// Each filter takes a config struct; start from its Default*Config, which
// holds PHP's defaults. A nil pointer field is PHP's null.
package filters

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("filters: invalid argument")

type argumentError struct {
	msg   string
	cause error
}

func (e *argumentError) Error() string { return e.msg }

func (e *argumentError) Unwrap() []error {
	if e.cause == nil {
		return []error{ErrInvalidArgument}
	}
	return []error{ErrInvalidArgument, e.cause}
}

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}

// invalidFrom reports cause (an ipnet error) as an ErrInvalidArgument.
func invalidFrom(cause error) error {
	return &argumentError{msg: cause.Error(), cause: cause}
}
