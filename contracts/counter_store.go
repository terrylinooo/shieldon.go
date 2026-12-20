package contracts

import "context"

// CounterStore is short-lived state for behaviour filters.
//
// Keys and pool names are built by Shieldon from a fixed prefix, numbers and
// IP addresses, so they only contain [A-Za-z0-9_.:/-]; a store that needs a
// narrower alphabet must map them itself. Members (session ids) may contain
// any characters.
//
// A store for production keeps every method atomic and, where the backend
// allows, one round trip, so a filter costs at most one atomic write per
// counter per request (Redis INCR + EXPIRE, cache add + increment, an
// UPSERT). Touch orders members by when they joined but expires them by when
// they were last seen. Concurrent touches of the same member stay correct;
// while other members join or leave at the same moment, a position may be
// off by one until the next touch.
//
// Every request that can trip a limit must see the same store. TTLs are in
// whole seconds.
type CounterStore interface {
	// Increment atomically adds one to a counter and returns the new value.
	// A missing or expired counter starts from zero and lives for at least
	// ttl seconds from its creation. Callers put the time window in the key,
	// so a store may extend the expiry without changing the result.
	Increment(ctx context.Context, key string, ttl int) (int, error)

	// Get returns the current value of a counter, or zero when it is missing
	// or expired.
	Get(ctx context.Context, key string) (int, error)

	// Forget deletes a counter. Deleting a missing counter is not an error.
	Forget(ctx context.Context, key string) error

	// Touch marks member as present in pool and returns its 1-based position
	// among the members present, ordered by when they joined. A member that
	// has not been touched for more than ttl seconds leaves the pool; when
	// it comes back it joins at the end.
	Touch(ctx context.Context, pool, member string, ttl int) (int, error)

	// ForgetPool removes every member of a pool, so each joins it anew on its
	// next Touch. Forgetting a missing pool is not an error.
	ForgetPool(ctx context.Context, pool string) error
}
