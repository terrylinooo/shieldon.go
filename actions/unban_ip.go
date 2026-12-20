package actions

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/rules"
)

// UnbanIP is an administrator lifting the ban of an IP address, permanent
// or temporary, manual or automatic (PHP UnbanIp).
//
// An allow is not a ban and is left alone. The filters may still challenge
// the address for what they counted; ResetCounters starts those counts
// over. It dispatches events.IPUnbanned.
type UnbanIP struct {
	rules  rules.RuleRepository
	events contracts.EventDispatcher
}

// NewUnbanIP returns the action. events may be nil.
func NewUnbanIP(rules rules.RuleRepository, events contracts.EventDispatcher) *UnbanIP {
	return &UnbanIP{rules: rules, events: events}
}

// Unban returns the ban that was lifted, and false when the address had
// none. It returns an error wrapping ErrInvalidArgument when the IP is not
// valid.
func (a *UnbanIP) Unban(ctx context.Context, ip string) (rules.Rule, bool, error) {
	return deleteRule(ctx, a.rules, a.events, ip,
		func(t enums.RuleType) bool { return t != enums.RuleTypeAllow },
		[]enums.RuleType{enums.RuleTypeDeny, enums.RuleTypeTemporaryDeny},
		func(rule rules.Rule) any { return &events.IPUnbanned{Rule: rule} })
}

// deleteRule deletes the rule of ip when its type is wanted, and
// dispatches the event made of it.
func deleteRule(ctx context.Context, repo rules.RuleRepository, dispatcher contracts.EventDispatcher, ip string,
	wanted func(enums.RuleType) bool, types []enums.RuleType, event func(rules.Rule) any,
) (rules.Rule, bool, error) {
	canonical, err := canonicalIP(ip)
	if err != nil {
		return rules.Rule{}, false, err
	}
	rule, err := repo.Find(ctx, canonical)
	if err != nil || rule == nil || !wanted(rule.Type()) {
		return rules.Rule{}, false, err
	}
	deleted, err := repo.Delete(ctx, canonical, types...)
	if err != nil || !deleted {
		return rules.Rule{}, false, err
	}
	return *rule, true, dispatch(ctx, dispatcher, event(*rule))
}
