package filters

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// RefererConfig sets a RefererFilter.
type RefererConfig struct {
	// Limit is how many requests without a Referer pass within Window
	// seconds.
	Limit      int
	Window     int
	IPv6Prefix int
}

// DefaultRefererConfig returns PHP's defaults: 10 requests an hour, IPv6
// clients by /64.
func DefaultRefererConfig() RefererConfig {
	return RefererConfig{Limit: 10, Window: 3600, IPv6Prefix: ipnet.DefaultIPv6Prefix}
}

// RefererFilter challenges clients that keep requesting pages without a
// Referer.
//
// People arrive without a Referer, then follow links that send one; a
// scraper that fetches URLs directly never does. Requests without a Referer
// are counted per client; more than Limit within Window seconds are
// challenged.
type RefererFilter struct {
	limit      int
	window     *Window
	ipv6Prefix int
}

var (
	_ inspection.DescribedStage = (*RefererFilter)(nil)
	_ inspection.Resettable     = (*RefererFilter)(nil)
)

// NewRefererFilter returns the filter. It returns an error wrapping
// ErrInvalidArgument when a number is out of range.
func NewRefererFilter(counters contracts.CounterStore, clock contracts.Clock, cfg RefererConfig) (*RefererFilter, error) {
	if err := ipnet.ValidateIPv6Prefix(cfg.IPv6Prefix); err != nil {
		return nil, invalidFrom(err)
	}
	if cfg.Limit < 1 {
		return nil, invalid("The referer limit must be at least 1, %d given.", cfg.Limit)
	}
	window, err := NewWindow(counters, clock, cfg.Window)
	if err != nil {
		return nil, err
	}
	return &RefererFilter{limit: cfg.Limit, window: window, ipv6Prefix: cfg.IPv6Prefix}, nil
}

// Describe says what the filter is.
func (*RefererFilter) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "referer",
		Name:        "Referer",
		Description: "Challenges clients that keep requesting pages without a Referer header, as scrapers fetching URLs directly do. One counter write per request without one.",
		Kind:        enums.StageKindFilter,
		Verdicts:    []enums.Action{enums.ActionChallenge},
		Cost:        enums.StageCostCounters,
		Settings:    []string{"filters.referer."},
	}
}

// Inspect passes a request with a Referer and counts one without.
func (f *RefererFilter) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if referer, _ := visitor.Header("referer"); phpstr.Trim(referer) != "" {
		return nil, nil
	}
	hits, retryAfter, err := f.window.Hit(ctx, "referer", ipnet.ClientKey(visitor.IP(), f.ipv6Prefix))
	if err != nil || hits <= f.limit {
		return nil, err
	}
	return inspection.Challenge(enums.ReasonMissingReferer, "", map[string]any{
		inspection.ContextLimit:      f.limit,
		inspection.ContextPeriod:     f.window.Seconds(),
		inspection.ContextRetryAfter: retryAfter,
	}), nil
}

// Reset starts the count of the client over.
func (f *RefererFilter) Reset(ctx context.Context, visitor *inspection.Visitor) error {
	return f.window.Forget(ctx, "referer", ipnet.ClientKey(visitor.IP(), f.ipv6Prefix))
}
