// Package probes holds the paths vulnerability scanners try (PHP Probes):
// patterns (ProbePattern), compiled into a catalogue (ProbeCatalogue) of
// named groups, the groups Shieldon ships (DefaultGroups), and the app's
// own routes (AppRoutes), which always win over a pattern.
package probes

import (
	"errors"
	"fmt"
)

// ErrInvalidProbePattern is wrapped by every *InvalidProbePatternError.
var ErrInvalidProbePattern = errors.New("probes: invalid probe pattern")

// InvalidProbePatternError is a probe pattern, or a catalogue of them, that
// cannot be used (PHP InvalidProbePattern). The message quotes the pattern
// and says what is wrong with it; InExceptions says whether it is one of a
// catalogue's exceptions (or their count) rather than of its groups.
type InvalidProbePatternError struct {
	Message      string
	InExceptions bool
}

func (e *InvalidProbePatternError) Error() string { return e.Message }

// Unwrap returns ErrInvalidProbePattern.
func (e *InvalidProbePatternError) Unwrap() error { return ErrInvalidProbePattern }

func invalidPattern(format string, args ...any) *InvalidProbePatternError {
	return &InvalidProbePatternError{Message: fmt.Sprintf(format, args...)}
}
