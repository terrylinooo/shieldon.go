package edge

import (
	"context"
	"time"
)

// Blocklist is an edge firewall's list of blocked addresses (a Cloudflare
// IP list, an AWS WAF IP set, ...), which Shieldon owns: Sync makes it
// hold the site's bans and nothing else, so give it a list of its own
// (PHP Contracts\EdgeBlocklist; it lives here because it names Entry and
// Set).
//
// A driver only reads and changes the list. What goes on it, the safety
// exclusions, the cap and the batching are Sync's. Read and Apply return
// a *SyncFailedError when the provider fails, or the error of ctx.
type Blocklist interface {
	// Provider returns the service, for messages: "Cloudflare".
	Provider() string

	// BatchSize returns the most entries one Apply call may add and
	// remove together, at least one.
	BatchSize() int

	// Normalize returns entry as the provider stores it, or false when it
	// cannot hold it (a range wider than the provider allows). Entries
	// that come out the same are merged; the result is checked against
	// the safety exclusions again, so a driver that widens an address to
	// a range never blocks a protected address with it.
	Normalize(entry Entry) (Entry, bool)

	// Read returns everything the list holds now. An item that comes out
	// as an entry already read goes to Set.Duplicates by its id, so it
	// can be removed.
	Read(ctx context.Context) (Set, error)

	// Apply adds add, removes remove (entries of current) and the items of
	// current.Duplicates(), at most BatchSize together, and returns the
	// set after the change (Set.With, which drops the duplicates). Sync
	// sends duplicates in batches of their own.
	Apply(ctx context.Context, current Set, add, remove []Entry) (Set, error)
}

// Sender sends one request to an edge firewall's API, for the edge
// drivers (PHP Contracts\EdgeHttp; it lives here because it names
// Response, and is named for its one method, as Go names such interfaces).
//
// HTTPSender sends through any contracts.HTTPClient; a framework layer may
// send through its own HTTP client and reuse the drivers as they are. An
// implementation bounds the request with a timeout, never follows
// redirects (they would carry the credentials to another host), and never
// lets the headers or the body, which hold the credentials, into the error
// it returns: build failures with InvalidRequest, Unreachable and
// Unexpected.
type Sender interface {
	// Send sends the request with ctx and returns the answer whatever its
	// status: the driver reads the provider's errors. provider is the
	// service, for error messages ("Cloudflare"). headers hold the
	// credentials and body may hold them too (a sign-in): both are
	// secrets. It returns an error when the request cannot be built or
	// sent.
	Send(ctx context.Context, provider, method, url string, headers map[string]string, body string) (Response, error)
}

// PauseFunc waits millis milliseconds between two polls of a provider, or
// before a try again. It returns early with the error of ctx when ctx is
// done. A nil PauseFunc in a driver's configuration means sleep.
type PauseFunc func(ctx context.Context, millis int) error

// sleep is the default PauseFunc.
func sleep(ctx context.Context, millis int) error {
	timer := time.NewTimer(time.Duration(millis) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func pauseOrSleep(pause PauseFunc) PauseFunc {
	if pause == nil {
		return sleep
	}
	return pause
}
