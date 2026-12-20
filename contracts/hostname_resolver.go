package contracts

import "context"

// HostnameResolver is the DNS lookups used by the rDNS and trusted bot
// rules.
//
// A failed lookup (no record, a server failure, the resolver's own timeout)
// is reported as "no record": an empty answer and a nil error. An error is
// returned only when the lookup could not be answered for the caller, such
// as when ctx is done or a cache in front of the resolver fails; callers
// treat it as no record too, but nothing caches it.
type HostnameResolver interface {
	// Hostname returns the PTR hostname of an IP address, lower-cased
	// without a trailing dot, or "" when there is no record.
	Hostname(ctx context.Context, ip string) (string, error)

	// Addresses returns the A and AAAA addresses of a hostname, or an empty
	// list when there are none.
	Addresses(ctx context.Context, hostname string) ([]string, error)
}
