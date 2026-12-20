package pipeline

import "strings"

// RefusedError is an order of the pipeline the order judge refuses
// (PHP PipelineRefused): it holds at least one error. Findings has every
// finding, the warnings too. It wraps ErrInvalidArgument.
type RefusedError struct {
	Findings []OrderFinding
}

// Error lists the errors: "This order of the pipeline is refused:
// allow_after_filter (ip), ...".
func (e *RefusedError) Error() string {
	var problems []string
	for _, finding := range e.Findings {
		if !finding.IsError() {
			continue
		}
		problem := string(finding.Problem)
		if finding.Stage != "" {
			problem += " (" + finding.Stage + ")"
		}
		problems = append(problems, problem)
	}
	return "This order of the pipeline is refused: " + strings.Join(problems, ", ") + "."
}

// Unwrap returns ErrInvalidArgument.
func (e *RefusedError) Unwrap() error { return ErrInvalidArgument }
