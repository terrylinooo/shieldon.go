// Package httpx reads the client of an HTTP request (PHP Http): the
// VisitorFactory that builds an inspection.Visitor from a request and its
// trusted proxies, the published ranges of the edge networks
// (EdgeRanges), and the two readings of a request path. It is named httpx
// so it does not shadow the standard library's net/http.
package httpx

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("httpx: invalid argument")

// ErrWriteFailed is wrapped by the error WriteEdgeRanges returns when the
// file cannot be written (PHP RuntimeException).
var ErrWriteFailed = errors.New("httpx: write failed")

// sentenceError carries the PHP sentence and what it wraps: the package's
// sentinel and, where there is one, the cause.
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

func invalid(format string, args ...any) error {
	return &sentenceError{msg: fmt.Sprintf(format, args...), kind: ErrInvalidArgument}
}

// invalidFrom reports cause (an ipnet error, say) as an ErrInvalidArgument
// with the cause's own message.
func invalidFrom(cause error) error {
	return &sentenceError{msg: cause.Error(), kind: ErrInvalidArgument, cause: cause}
}
