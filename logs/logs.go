// Package logs holds the record of what the firewall did to whom (PHP
// Logs, 2.x action logs): the Entry value, the Query that selects entries
// and the Repository that keeps them. Stores live in storage and
// storage/sqlstore.
package logs

import (
	"errors"
	"fmt"

	"github.com/terrylinooo/shieldon.go/enums"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("logs: invalid argument")

type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}

// checkAction returns an error unless action is one of enums.Actions, or
// "" when empty is allowed (a query on any action).
func checkAction(action enums.Action, empty bool) error {
	if _, ok := enums.ParseAction(string(action)); ok || (empty && action == "") {
		return nil
	}
	return invalid(`"%s" is not a valid action.`, action)
}

// checkReason returns an error unless reason is "" (none, or any in a
// query) or one of enums.Reasons.
func checkReason(reason enums.Reason) error {
	if _, ok := enums.ParseReason(string(reason)); ok || reason == "" {
		return nil
	}
	return invalid(`"%s" is not a valid reason.`, reason)
}
