// Package components holds the components built in the panel without code
// (PHP Components): conditions on the request (Condition), whether all or
// any of them must hold, and what to do with a request that matches
// (Component), run as a stage of the pipeline (Stage).
package components

import (
	"errors"
	"fmt"
)

// ErrInvalidComponent is wrapped by every *InvalidComponentError.
var ErrInvalidComponent = errors.New("components: invalid component")

// ErrNoStageID is wrapped by the error StageID and Describe return for a
// component that has no id yet (PHP LogicException): it is not stored.
var ErrNoStageID = errors.New("components: no stage id")

// noStageIDError is ErrNoStageID with PHP's message.
type noStageIDError struct{}

func (noStageIDError) Error() string { return "A component has no stage id before it is stored." }
func (noStageIDError) Unwrap() error { return ErrNoStageID }

// InvalidComponentError is a component definition that does not fit (PHP
// InvalidComponent), with the field at fault ("name",
// "conditions.2.value") when there is one, so a form can show the message
// next to it.
type InvalidComponentError struct {
	Message string
	// Field is the field at fault, or "" when there is none.
	Field string
	cause error
}

func (e *InvalidComponentError) Error() string { return e.Message }

// Unwrap returns ErrInvalidComponent and, when there is one, the error that
// caused it (an invalid IP range, or the condition's own error under
// Under).
func (e *InvalidComponentError) Unwrap() []error {
	if e.cause == nil {
		return []error{ErrInvalidComponent}
	}
	return []error{ErrInvalidComponent, e.cause}
}

// Under returns the same message with its field put under prefix
// ("conditions.2").
func (e *InvalidComponentError) Under(prefix string) *InvalidComponentError {
	field := prefix
	if e.Field != "" {
		field = prefix + "." + e.Field
	}
	return &InvalidComponentError{Message: e.Message, Field: field, cause: e}
}

func invalid(field, format string, args ...any) *InvalidComponentError {
	return &InvalidComponentError{Message: fmt.Sprintf(format, args...), Field: field}
}
