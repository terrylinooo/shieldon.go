// Package inspection holds what the inspection pipeline works with (PHP
// Inspection): the Visitor it inspects, the Verdict a stage returns, the
// Stage interfaces, their descriptions, the ban a deny may ask for
// (BanRequest) and the pipeline that runs the stages in order.
//
// The stages themselves live in inspection/checks (PHP Inspection\Rules)
// and inspection/filters (PHP Inspection\Filters).
package inspection

import (
	"errors"
	"fmt"
)

// MaxBanSeconds is the longest ban that may be asked for or stored: a
// hundred years. PHP keeps it as Actions\BanIp::MAX_SECONDS; it lives here,
// next to BanRequest, because rules and actions import this package.
const MaxBanSeconds int64 = 3_153_600_000

// Context keys of a Verdict.
const (
	// ContextRetryAfter is the seconds until the block ends. Visible.
	ContextRetryAfter = "retry_after"
	// ContextPosition is the place in the queue. Visible.
	ContextPosition = "position"
	// ContextLimit is the limit a filter counted against. Internal.
	ContextLimit = "limit"
	// ContextPeriod is the window a filter counted in, in seconds. Internal.
	ContextPeriod = "period"
	// ContextStoredRule holds the enums.RuleType value of the stored rule
	// that gave the verdict (PHP RuleListRule::STORED_RULE). Internal.
	//
	// Only checks.RuleListRule sets it. rules.TemporaryBans skips any
	// verdict carrying it, on the promise that the visitor already has a
	// rule, so a stage that sets it without one would let its visitors go
	// unbanned.
	ContextStoredRule = "stored_rule"
	// ContextEscalated holds the attempt count on the verdict of a request
	// that turned a temporary ban permanent, so the Firewall can announce
	// the escalation (PHP RuleListRule::ESCALATED). Internal.
	ContextEscalated = "escalated_after"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("inspection: invalid argument")

// argumentError is an ErrInvalidArgument whose message is the PHP sentence.
type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}
