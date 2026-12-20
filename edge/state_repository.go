package edge

import (
	"context"
	"time"
)

// StateRepository keeps what the edge sync last did, for an admin screen
// and health checks: the last run of each provider (SyncRecord) and the
// entries each provider held after it, so a ban can be shown as at the
// edge or not yet (PHP Contracts\EdgeStateRepository; it lives here
// because it names SyncResult and SyncRecord).
//
// It is a record, never a source: the sync always reads the provider
// itself, so a store that lost this state only shows less until the next
// run. Every method returns an error when the store fails or ctx is done.
type StateRepository interface {
	// Record keeps result as its provider's last run, at at, and, when
	// result.Held is known (not nil), the entries it held after it in place
	// of those recorded before. A run whose list could not be read keeps
	// the entries recorded before: they are the last ones known. A dry run
	// changed nothing and is not recorded. It returns an error wrapping
	// ErrInvalidArgument when the provider's name is empty or longer than
	// 64 bytes.
	Record(ctx context.Context, result SyncResult, at time.Time) error

	// Syncs returns the last run of each provider, sorted by name.
	Syncs(ctx context.Context) ([]SyncRecord, error)

	// Holders tells which providers held each of cidrs (canonical,
	// Entry.CIDR) after their last run: provider names, sorted, by CIDR.
	// CIDRs no provider held are left out.
	Holders(ctx context.Context, cidrs []string) (map[string][]string, error)

	// Entries returns the entries the provider name held after its last
	// run, sorted by CIDR as text (byte order, so IPv4 and IPv6
	// interleave: a fixed order that pages stably, not a numeric one),
	// limit of them from offset, for an admin screen that pages through
	// them. search keeps those whose CIDR contains it (case is ignored; a
	// whole address is first written the canonical way, so 2001:0db8::1
	// finds 2001:db8::1/128); one with a character no CIDR has matches
	// none. A negative limit or offset counts as zero.
	Entries(ctx context.Context, name, search string, limit, offset int) ([]string, error)

	// CountEntries returns how many entries Entries has for name and
	// search in all.
	CountEntries(ctx context.Context, name, search string) (int, error)

	// KeepOnly forgets every provider but names, such as one taken out of
	// the configuration.
	KeepOnly(ctx context.Context, names []string) error
}
