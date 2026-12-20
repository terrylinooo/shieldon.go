// Package rules holds the stored allow and deny decisions about IP
// addresses (PHP Rules): the Rule value, the RuleRepository that keeps
// them, the Escalation policy, and the two writers that turn verdicts into
// bans, TemporaryBans and RequestedBans.
package rules

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("rules: invalid argument")

type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}
