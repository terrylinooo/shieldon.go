package rules

// Escalation says when a temporary ban becomes a permanent one (2.x "failed
// attempts in a row", data circle).
//
// A temporarily banned visitor who keeps sending requests, each at most
// Within seconds after the previous one, is a script rather than a person
// reading a challenge page. After Attempts such requests the ban becomes
// permanent. A pause longer than ResetAfter seconds starts the count over.
// 2.x defaults: 10 attempts, 5 seconds, 1800 seconds; 2.x left escalation
// off unless configured, and so does 3.x.
//
// Attempts includes the request that triggers the escalation: with 10, the
// 10th quick request after the ban is denied. 2.x's buffer of 10 denied the
// 11th; set 11 here for the exact 2.x threshold.
//
// A permanent ban has no expiry. Shared IP addresses (NAT, offices, mobile
// carriers) and pages that fire many requests at once can reach the
// threshold without any script involved.
type Escalation struct {
	attempts   int
	within     int
	resetAfter int
}

// DefaultEscalation returns the 2.x policy: 10 attempts, 5 seconds, 1800
// seconds.
func DefaultEscalation() Escalation { return Escalation{attempts: 10, within: 5, resetAfter: 1800} }

// NewEscalation returns a policy. It returns an error wrapping
// ErrInvalidArgument when a value is below one or resetAfter is below
// within.
func NewEscalation(attempts, within, resetAfter int) (Escalation, error) {
	for _, v := range []struct {
		name  string
		value int
	}{{"attempts", attempts}, {"within", within}, {"resetAfter", resetAfter}} {
		if v.value < 1 {
			return Escalation{}, invalid("Escalation %s must be at least 1, %d given.", v.name, v.value)
		}
	}
	if resetAfter < within {
		return Escalation{}, invalid("Escalation resetAfter must not be shorter than within.")
	}
	return Escalation{attempts: attempts, within: within, resetAfter: resetAfter}, nil
}

// Attempts returns the quick requests that turn the ban permanent.
func (e Escalation) Attempts() int { return e.attempts }

// Within returns the most seconds between two requests that count as quick.
func (e Escalation) Within() int { return e.within }

// ResetAfter returns the pause, in seconds, that starts the count over.
func (e Escalation) ResetAfter() int { return e.resetAfter }
