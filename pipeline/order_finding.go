package pipeline

import "github.com/terrylinooo/shieldon.go/enums"

// OrderFinding is one thing the order judge found: the problem, the stage
// it is about and, when another stage causes it, that one ("" for none).
type OrderFinding struct {
	Problem enums.OrderProblem
	Stage   string
	Other   string
}

// Severity returns the problem's severity.
func (f OrderFinding) Severity() enums.FindingSeverity { return f.Problem.Severity() }

// IsError reports whether the problem is an error, which refuses the order.
func (f OrderFinding) IsError() bool { return f.Severity() == enums.FindingSeverityError }
