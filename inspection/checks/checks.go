// Package checks holds the rule stages of the inspection pipeline (PHP
// Inspection\Rules, renamed so it does not clash with package rules): the
// IP, user agent, header and reverse DNS lists, the stored rules, the
// trusted crawlers, the honeypot and the scanner probes, and the Tripwire
// the last two share.
package checks

import (
	"errors"
	"fmt"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("checks: invalid argument")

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

// invalidFrom reports cause (an error of another package) as an
// ErrInvalidArgument too.
func invalidFrom(cause error) error {
	return &argumentError{msg: cause.Error(), cause: cause}
}

// fragmentsFrom returns the case-insensitive substrings of a list (PHP
// Fragments::from). It returns an error when one is blank.
func fragmentsFrom(fragments []string, what string) ([]string, error) {
	list := make([]string, 0, len(fragments))
	for _, fragment := range fragments {
		if phpstr.Trim(fragment) == "" {
			return nil, invalid("Every %s fragment must be a non-blank string.", what)
		}
		list = append(list, fragment)
	}
	return list, nil
}

// findFragment returns the first fragment found in subject, ignoring ASCII
// letter case as PHP's stripos() does.
func findFragment(subject string, fragments []string) (string, bool) {
	lower := phpstr.Lower(subject)
	for _, fragment := range fragments {
		if strings.Contains(lower, phpstr.Lower(fragment)) {
			return fragment, true
		}
	}
	return "", false
}
