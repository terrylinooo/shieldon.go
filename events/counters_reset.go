package events

// CountersReset is dispatched when an administrator starts the filter
// counts of an address over (actions.ResetCounters).
type CountersReset struct {
	IP string
}
