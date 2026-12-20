package edge

import "github.com/terrylinooo/shieldon.go/edge/edgeresult"

// SyncResult is how one provider's sync went, or would go in a dry run
// (PHP EdgeSyncResult). It is declared in package edgeresult; see
// edgeresult.SyncResult.
type SyncResult = edgeresult.SyncResult

// ExclusionCount is how many bans were left out for one reason (an
// enums.EdgeExclusion value).
type ExclusionCount = edgeresult.ExclusionCount
