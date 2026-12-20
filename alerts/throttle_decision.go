package alerts

// ThrottleDecision is what Throttle.Hit allows (PHP ThrottleDecision):
// whether to send this alert, and the summary of earlier windows to send
// first, if one is due.
type ThrottleDecision struct {
	Send    bool
	Summary *Suppressed
}
