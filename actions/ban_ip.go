package actions

import (
	"context"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/rules"
)

// BanIP is an administrator banning an IP address (PHP BanIp; 2.x: the
// panel's "ban" button).
//
// The visitor is refused, not challenged: a CAPTCHA cannot lift a manual
// ban. The ban replaces any rule the address had, an allow included. It
// dispatches events.IPBanned with Manual set.
type BanIP struct {
	rules  rules.RuleRepository
	clock  contracts.Clock
	events contracts.EventDispatcher
}

// NewBanIP returns the action. events may be nil.
func NewBanIP(rules rules.RuleRepository, clock contracts.Clock, events contracts.EventDispatcher) *BanIP {
	return &BanIP{rules: rules, clock: clock, events: events}
}

// Ban bans ip for good and returns the ban as stored. It returns an error
// wrapping ErrInvalidArgument when the IP is not valid.
func (a *BanIP) Ban(ctx context.Context, ip string) (rules.Rule, error) {
	return a.ban(ctx, ip, 0)
}

// BanFor bans ip for seconds, between 1 and MaxSeconds. It returns an
// error wrapping ErrInvalidArgument when the IP is not valid or seconds is
// out of range.
func (a *BanIP) BanFor(ctx context.Context, ip string, seconds int64) (rules.Rule, error) {
	if seconds < 1 || seconds > MaxSeconds {
		return rules.Rule{}, invalid("A ban must last between 1 and %d seconds (leave the duration out for a permanent ban), %d given.", MaxSeconds, seconds)
	}
	return a.ban(ctx, ip, seconds)
}

// ban stores the rule for seconds, or for good when seconds is 0. The
// clock is read once, for the creation time and the expiry both (PHP
// $now), so a second boundary cannot shorten the rule.
func (a *BanIP) ban(ctx context.Context, ip string, seconds int64) (rules.Rule, error) {
	now := a.clock.Now()
	var expiresAt time.Time
	if seconds > 0 {
		expiresAt = after(now, seconds)
	}
	rule, err := rules.Deny(ip, enums.ReasonManualBan, now, expiresAt)
	if err != nil {
		return rules.Rule{}, refused(err)
	}
	if err := a.rules.Save(ctx, rule); err != nil {
		return rules.Rule{}, err
	}
	return rule, dispatch(ctx, a.events, &events.IPBanned{Rule: rule, Manual: true})
}
