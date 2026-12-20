package events

// ExpiredPruned is dispatched after a clean-up (actions.PruneExpired).
type ExpiredPruned struct {
	// Rules is the number of expired rules deleted.
	Rules int
	// Logs is the number of log entries deleted for being older than the
	// retention.
	Logs int
}
