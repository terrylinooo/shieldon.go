package logs

import (
	"context"
	"time"
)

// Repository is the record of what the firewall did to whom (PHP
// Contracts\LogRepository; it lives here because it names Entry and
// Query). Entries are written after the response, never on the request
// path. Every method returns an error when the store fails or ctx is done.
type Repository interface {
	// Append stores an entry; the store assigns its id.
	Append(ctx context.Context, entry Entry) error

	// Query returns the entries matching q, newest first (by occurrence,
	// then by id), with their ids.
	Query(ctx context.Context, q Query) ([]Entry, error)

	// Count returns the number of entries matching q, ignoring its limit
	// and offset.
	Count(ctx context.Context, q Query) (int, error)

	// Prune deletes every entry that occurred before cutoff and returns how
	// many were deleted.
	Prune(ctx context.Context, cutoff time.Time) (int, error)
}
