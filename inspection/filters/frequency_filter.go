package filters

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// FrequencyConfig sets a FrequencyFilter. A nil limit is off.
type FrequencyConfig struct {
	PerSecond  *int
	PerMinute  *int
	PerHour    *int
	PerDay     *int
	IPv6Prefix int
}

// DefaultFrequencyConfig returns PHP's defaults: every limit off, IPv6
// clients counted by /64.
func DefaultFrequencyConfig() FrequencyConfig {
	return FrequencyConfig{IPv6Prefix: ipnet.DefaultIPv6Prefix}
}

type frequencyLimit struct {
	window *Window
	limit  int
	reason enums.Reason
}

// FrequencyFilter challenges clients that request pages too often.
//
// Each limit counts requests per client in a fixed window (a second, a
// minute, an hour, a day); a request over any limit is challenged. Every
// request is counted in every window, so the cost is one atomic increment
// per enabled limit.
//
// When several limits trip, the verdict reports the one that blocks the
// client longest. Context: limit, period (seconds) and retry_after.
type FrequencyFilter struct {
	limits     []frequencyLimit
	ipv6Prefix int
}

var (
	_ inspection.DescribedStage = (*FrequencyFilter)(nil)
	_ inspection.Resettable     = (*FrequencyFilter)(nil)
)

// NewFrequencyFilter returns the filter. It returns an error wrapping
// ErrInvalidArgument when a limit is below one or the IPv6 prefix is not
// between 1 and 128.
func NewFrequencyFilter(counters contracts.CounterStore, clock contracts.Clock, cfg FrequencyConfig) (*FrequencyFilter, error) {
	if err := ipnet.ValidateIPv6Prefix(cfg.IPv6Prefix); err != nil {
		return nil, invalidFrom(err)
	}
	f := &FrequencyFilter{ipv6Prefix: cfg.IPv6Prefix}
	for _, l := range []struct {
		seconds int
		limit   *int
		reason  enums.Reason
	}{
		{1, cfg.PerSecond, enums.ReasonSecondlyLimit},
		{60, cfg.PerMinute, enums.ReasonMinutelyLimit},
		{3600, cfg.PerHour, enums.ReasonHourlyLimit},
		{86400, cfg.PerDay, enums.ReasonDailyLimit},
	} {
		if l.limit == nil {
			continue
		}
		if *l.limit < 1 {
			return nil, invalid("Frequency limits must be at least 1 or null, %d given.", *l.limit)
		}
		window, _ := NewWindow(counters, clock, l.seconds)
		f.limits = append(f.limits, frequencyLimit{window: window, limit: *l.limit, reason: l.reason})
	}
	return f, nil
}

// Describe says what the filter is.
func (*FrequencyFilter) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "frequency",
		Name:        "Request frequency",
		Description: "Challenges a client (an IPv4 address or an IPv6 network) that sends more requests a second, a minute, an hour or a day than allowed. One counter write per limit on every request.",
		Kind:        enums.StageKindFilter,
		Verdicts:    []enums.Action{enums.ActionChallenge},
		Cost:        enums.StageCostCounters,
		Settings:    []string{"filters.frequency."},
	}
}

// Inspect counts the request in every window and challenges a client over
// a limit.
func (f *FrequencyFilter) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	client := ipnet.ClientKey(visitor.IP(), f.ipv6Prefix)
	var tripped *frequencyLimit
	trippedRetry := 0
	// Every window is counted, even after one trips, so each stays accurate.
	for i := range f.limits {
		l := &f.limits[i]
		hits, retryAfter, err := l.window.Hit(ctx, "frequency", client)
		if err != nil {
			return nil, err
		}
		if hits > l.limit && (tripped == nil || retryAfter >= trippedRetry) {
			tripped, trippedRetry = l, retryAfter
		}
	}
	if tripped == nil {
		return nil, nil
	}
	return inspection.Challenge(tripped.reason, "", map[string]any{
		inspection.ContextLimit:      tripped.limit,
		inspection.ContextPeriod:     tripped.window.Seconds(),
		inspection.ContextRetryAfter: trippedRetry,
	}), nil
}

// Reset starts every window of the client over.
func (f *FrequencyFilter) Reset(ctx context.Context, visitor *inspection.Visitor) error {
	client := ipnet.ClientKey(visitor.IP(), f.ipv6Prefix)
	for _, l := range f.limits {
		if err := l.window.Forget(ctx, "frequency", client); err != nil {
			return err
		}
	}
	return nil
}
