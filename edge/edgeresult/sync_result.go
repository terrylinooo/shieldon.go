package edgeresult

import (
	"fmt"
	"strings"
)

// SyncResult is how one provider's sync went, or would go in a dry run
// (PHP EdgeSyncResult).
//
// ToAdd and ToRemove are the difference found between what the provider
// should hold and what it held, and Duplicates the items it held twice for
// one entry, which are removed too; Added and Removed (duplicates
// included) count what was applied, in batches, before any failure. Error
// is safe to log and to show; "" means the run succeeded. A provider that
// failed is left as the applied batches made it, and the next run carries
// on from there.
//
// Once the cap is reached the older bans are not examined, so Excluded
// counts only the bans examined, and OverCap is an upper bound: some of
// those bans would have been left out anyway (reserved, allowed, ...).
//
// Held is what the provider holds after the run as far as the sync knows
// (canonical CIDRs, Entry.CIDR): what it read, with the batches that went
// through applied (a dry run applies none). It is nil when the list could
// not be read; an empty non-nil slice is a list read empty.
type SyncResult struct {
	// Name is the provider's name in the sync ("cloudflare").
	Name string
	// Provider is the service ("Cloudflare").
	Provider string
	DryRun   bool
	ToAdd    []Entry
	ToRemove []Entry
	Added    int
	Removed  int
	// Unchanged counts the entries the provider held already and keeps.
	Unchanged int
	// Excluded counts the bans left out, by enums.EdgeExclusion value, in
	// the order they were first left out.
	Excluded []ExclusionCount
	// OverCap counts the bans past the cap, not examined: at most this
	// many were left out for the cap.
	OverCap int
	// Duplicates counts the items the provider held twice for one entry.
	Duplicates int
	Error      string
	Held       []string
}

// ExclusionCount is how many bans were left out for one reason (an
// enums.EdgeExclusion value).
type ExclusionCount struct {
	Why   string
	Count int
}

// Succeeded reports whether the run did not fail.
func (r SyncResult) Succeeded() bool { return r.Error == "" }

// Summary returns one line for a log or a console: "cloudflare
// (Cloudflare): 2 added, 1 removed, 40 unchanged; 2 duplicate items; left
// out: 1 reserved; at most 3 over the cap".
func (r SyncResult) Summary() string {
	var counts string
	if r.DryRun {
		counts = fmt.Sprintf("dry run, would add %d and remove %d, %d unchanged", len(r.ToAdd), len(r.ToRemove), r.Unchanged)
	} else {
		counts = fmt.Sprintf("%d added, %d removed, %d unchanged", r.Added, r.Removed, r.Unchanged)
	}
	if r.Duplicates > 0 {
		counts += fmt.Sprintf("; %d duplicate items", r.Duplicates)
	}
	if len(r.Excluded) > 0 {
		parts := make([]string, len(r.Excluded))
		for i, e := range r.Excluded {
			parts[i] = fmt.Sprintf("%d %s", e.Count, e.Why)
		}
		counts += "; left out: " + strings.Join(parts, ", ")
	}
	if r.OverCap > 0 {
		counts += fmt.Sprintf("; at most %d over the cap", r.OverCap)
	}
	if r.Error != "" {
		counts += "; failed: " + r.Error
	}
	return fmt.Sprintf("%s (%s): %s", r.Name, r.Provider, counts)
}
