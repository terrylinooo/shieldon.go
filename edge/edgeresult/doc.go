// Package edgeresult holds the values an edge sync reports: the blocklist
// entry and the per-provider result. It sits apart from package edge so
// that events.EdgeSynced can carry the results without pulling the edge
// providers (and their HTTP and crypto code) into every program that uses
// the Firewall. Package edge re-exports these types under their usual
// names (edge.Entry, edge.SyncResult, edge.ExclusionCount).
package edgeresult
