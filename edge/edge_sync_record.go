package edge

import (
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
)

// SyncRecord is the last sync of one edge provider, as a StateRepository
// keeps it for an admin screen or a health check: when it ran, what it
// changed and whether it failed (PHP EdgeSyncRecord). The difference
// itself is not kept.
type SyncRecord struct {
	// Name is the provider's name in the sync ("cloudflare").
	Name string
	// Provider is the service ("Cloudflare").
	Provider string
	// SyncedAt is when the run happened, to the second, in UTC.
	SyncedAt   time.Time
	Added      int
	Removed    int
	Unchanged  int
	Duplicates int
	// Excluded counts the bans left out, by enums.EdgeExclusion value,
	// sorted by value (as every store reads them back).
	Excluded []ExclusionCount
	OverCap  int
	// Error is safe to show; "" when the run succeeded.
	Error string
	// Held is the number of entries the provider holds after the run, or
	// nil when its list could not be read.
	Held *int
}

// NewSyncRecord returns rec with SyncedAt truncated to the second, in UTC,
// as PHP's constructor keeps it.
func NewSyncRecord(rec SyncRecord) SyncRecord {
	rec.SyncedAt = clock.Truncate(rec.SyncedAt)
	return rec
}

// SyncRecordFromResult returns the record of a run at at.
func SyncRecordFromResult(result SyncResult, at time.Time) SyncRecord {
	rec := SyncRecord{
		Name:       result.Name,
		Provider:   result.Provider,
		SyncedAt:   at,
		Added:      result.Added,
		Removed:    result.Removed,
		Unchanged:  result.Unchanged,
		Duplicates: result.Duplicates,
		Excluded:   result.Excluded,
		OverCap:    result.OverCap,
		Error:      result.Error,
	}
	if result.Held != nil {
		held := len(result.Held)
		rec.Held = &held
	}
	return NewSyncRecord(rec)
}

// Succeeded reports whether the run did not fail.
func (r SyncRecord) Succeeded() bool { return r.Error == "" }
