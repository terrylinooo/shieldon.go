package filters

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// MultiSessionConfig sets a MultiSessionFilter.
type MultiSessionConfig struct {
	// Limit is how many sessions one client may have active within Window
	// seconds.
	Limit      int
	Window     int
	IPv6Prefix int
}

// DefaultMultiSessionConfig returns PHP's defaults: 5 sessions an hour,
// IPv6 clients by /64.
func DefaultMultiSessionConfig() MultiSessionConfig {
	return MultiSessionConfig{Limit: 5, Window: 3600, IPv6Prefix: ipnet.DefaultIPv6Prefix}
}

// MultiSessionFilter challenges clients that open many sessions.
//
// A browser keeps its session cookie; a bot that drops cookies starts a new
// session on every request. Sessions active within the last Window seconds
// are tracked per client; a session beyond the first Limit is challenged.
// Visitors without a session are left alone. Passing a challenge empties
// the client's pool (Reset).
type MultiSessionFilter struct {
	counters   contracts.CounterStore
	limit      int
	window     int
	ipv6Prefix int
}

var (
	_ inspection.DescribedStage = (*MultiSessionFilter)(nil)
	_ inspection.Resettable     = (*MultiSessionFilter)(nil)
)

// NewMultiSessionFilter returns the filter. It returns an error wrapping
// ErrInvalidArgument when a number is out of range.
func NewMultiSessionFilter(counters contracts.CounterStore, cfg MultiSessionConfig) (*MultiSessionFilter, error) {
	if err := ipnet.ValidateIPv6Prefix(cfg.IPv6Prefix); err != nil {
		return nil, invalidFrom(err)
	}
	if cfg.Limit < 1 || cfg.Window < 1 {
		return nil, invalid("The session limit and window must be at least 1.")
	}
	return &MultiSessionFilter{counters: counters, limit: cfg.Limit, window: cfg.Window, ipv6Prefix: cfg.IPv6Prefix}, nil
}

// Describe says what the filter is.
func (*MultiSessionFilter) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "multi_session",
		Name:        "Sessions per client",
		Description: "Challenges a client that opens more sessions than allowed, as bots dropping their cookies do. Needs the middleware's SessionID option, and the app's session middleware to run before Shieldon's; people behind one shared address share the limit. One counter write per request with a session.",
		Kind:        enums.StageKindFilter,
		Verdicts:    []enums.Action{enums.ActionChallenge},
		Cost:        enums.StageCostCounters,
		Settings:    []string{"filters.multi_session."},
	}
}

// Inspect places the visitor's session in the client's pool.
func (f *MultiSessionFilter) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if visitor.SessionID() == "" {
		return nil, nil
	}
	position, err := f.counters.Touch(ctx, f.pool(visitor), visitor.SessionID(), f.window)
	if err != nil || position <= f.limit {
		return nil, err
	}
	return inspection.Challenge(enums.ReasonTooManySessions, "", map[string]any{
		inspection.ContextLimit:  f.limit,
		inspection.ContextPeriod: f.window,
	}), nil
}

// Reset empties the client's pool.
func (f *MultiSessionFilter) Reset(ctx context.Context, visitor *inspection.Visitor) error {
	return f.counters.ForgetPool(ctx, f.pool(visitor))
}

func (f *MultiSessionFilter) pool(visitor *inspection.Visitor) string {
	return "shieldon:sessions:" + ipnet.ClientKey(visitor.IP(), f.ipv6Prefix)
}
