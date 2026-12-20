// Package edge pushes Shieldon's bans to edge firewalls (PHP Edge). Stage
// 4 of the port brings the values the edge state stores keep (Entry,
// SyncResult, SyncRecord) and the StateRepository interface; the providers
// and the sync come with stage 7.
package edge

import "errors"

// ErrInvalidArgument is wrapped by every error the edge state stores
// return for a value that does not fit (PHP InvalidArgumentException),
// such as a provider name they cannot keep.
var ErrInvalidArgument = errors.New("edge: invalid argument")
