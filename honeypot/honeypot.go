// Package honeypot holds the decoy URLs a site hides in its scripts (PHP
// Honeypot): one Trap, the TrapSet of a site and its JSON file format, the
// TrapFile on disk, and the TrapGenerator that makes them.
package honeypot

import (
	"errors"
	"fmt"
)

// ErrInvalidTrapFile is wrapped by every *InvalidTrapFileError.
var ErrInvalidTrapFile = errors.New("honeypot: invalid trap file")

// ErrInvalidArgument is wrapped by the errors TrapGenerator.Generate returns
// for a count or a keyword out of bounds.
var ErrInvalidArgument = errors.New("honeypot: invalid argument")

// ErrGaveUp is wrapped by the error TrapGenerator.Generate returns when the
// allowed function refuses too many paths in a row (PHP RuntimeException).
var ErrGaveUp = errors.New("honeypot: gave up")

// ErrWriteFailed is wrapped by the error TrapFile.Write returns (PHP
// RuntimeException).
var ErrWriteFailed = errors.New("honeypot: write failed")

// InvalidTrapFileError is a trap file, or one of its traps, that cannot be
// used (PHP InvalidTrapFile). The message says what is wrong; it never
// quotes more of the file than a path.
type InvalidTrapFileError struct{ Message string }

func (e *InvalidTrapFileError) Error() string { return e.Message }

// Unwrap returns ErrInvalidTrapFile.
func (e *InvalidTrapFileError) Unwrap() error { return ErrInvalidTrapFile }

func invalidTrapFile(format string, args ...any) error {
	return &InvalidTrapFileError{Message: fmt.Sprintf(format, args...)}
}

type sentenceError struct {
	msg   string
	kind  error
	cause error
}

func (e *sentenceError) Error() string { return e.msg }

func (e *sentenceError) Unwrap() []error {
	if e.cause == nil {
		return []error{e.kind}
	}
	return []error{e.kind, e.cause}
}
