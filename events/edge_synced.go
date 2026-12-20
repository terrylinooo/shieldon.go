package events

import "github.com/terrylinooo/shieldon.go/edge/edgeresult"

// EdgeSynced is dispatched after the bans were pushed to the edge
// firewalls (actions.SyncEdge), or a dry run worked out what would be
// pushed.
type EdgeSynced struct {
	// Results has one result per provider, in the order they ran (PHP
	// keys them by the provider's name; SyncResult.Name holds it).
	// edge.SyncResult is the same type.
	Results []edgeresult.SyncResult
	DryRun  bool
}

// Succeeded reports whether every provider's run succeeded.
func (e *EdgeSynced) Succeeded() bool {
	for _, result := range e.Results {
		if !result.Succeeded() {
			return false
		}
	}
	return true
}
