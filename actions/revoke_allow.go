package actions

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/rules"
)

// RevokeAllow is an administrator taking back the allow of an IP address,
// so the address goes through every stage again (PHP RevokeAllow). The
// counterpart of UnbanIP: a ban is not an allow and is left alone. It
// dispatches events.AllowRevoked.
type RevokeAllow struct {
	rules  rules.RuleRepository
	events contracts.EventDispatcher
}

// NewRevokeAllow returns the action. events may be nil.
func NewRevokeAllow(rules rules.RuleRepository, events contracts.EventDispatcher) *RevokeAllow {
	return &RevokeAllow{rules: rules, events: events}
}

// Revoke returns the allow that was deleted, and false when the address
// had none. It returns an error wrapping ErrInvalidArgument when the IP is
// not valid.
func (a *RevokeAllow) Revoke(ctx context.Context, ip string) (rules.Rule, bool, error) {
	return deleteRule(ctx, a.rules, a.events, ip,
		func(t enums.RuleType) bool { return t == enums.RuleTypeAllow },
		[]enums.RuleType{enums.RuleTypeAllow},
		func(rule rules.Rule) any { return &events.AllowRevoked{Rule: rule} })
}
