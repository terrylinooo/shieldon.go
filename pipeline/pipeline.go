// Package pipeline holds what the Rule components page works with (PHP
// Pipeline): the stages of the pipeline in their order and switched on or
// off (Layout, of Entry), Shieldon's own stages (BuiltinStages), the judge
// of an order (Judge, OrderFinding, RefusedError) and the dry run of a
// sample request (Trial). The PHP class names drop their Pipeline prefix,
// which the package name already says.
package pipeline

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is wrapped by the errors this package returns for a
// value that does not fit (PHP InvalidArgumentException), and by
// *RefusedError.
var ErrInvalidArgument = errors.New("pipeline: invalid argument")

// argumentError is an ErrInvalidArgument whose message is the PHP sentence.
type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}
