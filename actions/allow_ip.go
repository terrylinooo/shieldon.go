package actions

import (
	"context"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/rules"
)

// AllowIP is an administrator allowing an IP address (PHP AllowIp; 2.x:
// the panel's "allow" button).
//
// The visitor skips every stage after the rule list (checks.RuleListRule),
// the filters included. The allow replaces any rule the address had, a ban
// included. It dispatches events.IPAllowed.
type AllowIP struct {
	rules  rules.RuleRepository
	clock  contracts.Clock
	events contracts.EventDispatcher
}

// NewAllowIP returns the action. events may be nil.
func NewAllowIP(rules rules.RuleRepository, clock contracts.Clock, events contracts.EventDispatcher) *AllowIP {
	return &AllowIP{rules: rules, clock: clock, events: events}
}

// Allow allows ip for good and returns the allow as stored. It returns an
// error wrapping ErrInvalidArgument when the IP is not valid.
func (a *AllowIP) Allow(ctx context.Context, ip string) (rules.Rule, error) {
	return a.allow(ctx, ip, 0)
}

// AllowFor allows ip for seconds, between 1 and MaxSeconds. It returns an
// error wrapping ErrInvalidArgument when the IP is not valid or seconds is
// out of range.
func (a *AllowIP) AllowFor(ctx context.Context, ip string, seconds int64) (rules.Rule, error) {
	if seconds < 1 || seconds > MaxSeconds {
		return rules.Rule{}, invalid("An allow must last between 1 and %d seconds (leave the duration out for a permanent allow), %d given.", MaxSeconds, seconds)
	}
	return a.allow(ctx, ip, seconds)
}

// allow stores the rule for seconds, or for good when seconds is 0. The
// clock is read once, for the creation time and the expiry both (PHP
// $now), so a second boundary cannot shorten the rule.
func (a *AllowIP) allow(ctx context.Context, ip string, seconds int64) (rules.Rule, error) {
	now := a.clock.Now()
	var expiresAt time.Time
	if seconds > 0 {
		expiresAt = after(now, seconds)
	}
	rule, err := rules.Allow(ip, now, expiresAt)
	if err != nil {
		return rules.Rule{}, refused(err)
	}
	if err := a.rules.Save(ctx, rule); err != nil {
		return rules.Rule{}, err
	}
	return rule, dispatch(ctx, a.events, &events.IPAllowed{Rule: rule})
}
