package filters

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// SessionLimitConfig sets a SessionLimitFilter.
type SessionLimitConfig struct {
	// Limit is how many visitors may be online at once; a visitor is
	// online until Period seconds after their last request.
	Limit      int
	Period     int
	IPv6Prefix int
}

// DefaultSessionLimitConfig returns PHP's defaults: 1000 visitors, 300
// seconds, IPv6 clients by /64.
func DefaultSessionLimitConfig() SessionLimitConfig {
	return SessionLimitConfig{Limit: 1000, Period: 300, IPv6Prefix: ipnet.DefaultIPv6Prefix}
}

// SessionLimitFilter caps how many visitors are online at once; the rest
// wait in a queue.
//
// Visitors are admitted in arrival order: the first Limit are let through,
// later ones get a queue verdict whose position context says how many
// visitors are ahead of them. Visitors are identified by session id, or by
// client when they have none. A bot that drops cookies takes a new seat on
// every request, so run this filter behind the frequency filter.
type SessionLimitFilter struct {
	counters   contracts.CounterStore
	limit      int
	period     int
	ipv6Prefix int
}

var _ inspection.DescribedStage = (*SessionLimitFilter)(nil)

// NewSessionLimitFilter returns the filter. It returns an error wrapping
// ErrInvalidArgument when a number is out of range.
func NewSessionLimitFilter(counters contracts.CounterStore, cfg SessionLimitConfig) (*SessionLimitFilter, error) {
	if err := ipnet.ValidateIPv6Prefix(cfg.IPv6Prefix); err != nil {
		return nil, invalidFrom(err)
	}
	if cfg.Limit < 1 || cfg.Period < 1 {
		return nil, invalid("The online limit and period must be at least 1.")
	}
	return &SessionLimitFilter{counters: counters, limit: cfg.Limit, period: cfg.Period, ipv6Prefix: cfg.IPv6Prefix}, nil
}

// Describe says what the filter is.
func (*SessionLimitFilter) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "session_limit",
		Name:        "Online visitors",
		Description: "Lets a set number of visitors be online at once; the others wait in a queue and move up as visitors leave. Keep the frequency filter in front: a bot that drops its cookie takes a seat per request. One counter write per request.",
		Kind:        enums.StageKindFilter,
		Verdicts:    []enums.Action{enums.ActionQueue},
		Cost:        enums.StageCostCounters,
		Settings:    []string{"filters.session_limit."},
	}
}

// Inspect admits or queues the visitor.
func (f *SessionLimitFilter) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	member := "ip:" + ipnet.ClientKey(visitor.IP(), f.ipv6Prefix)
	if visitor.SessionID() != "" {
		member = "session:" + visitor.SessionID()
	}
	position, err := f.counters.Touch(ctx, "shieldon:online", member, f.period)
	if err != nil || position <= f.limit {
		return nil, err
	}
	return inspection.Queue(enums.ReasonOnlineLimitReached, map[string]any{
		inspection.ContextPosition: position - f.limit,
		inspection.ContextLimit:    f.limit,
	}), nil
}
