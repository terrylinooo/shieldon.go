package checks

import (
	"context"
	"fmt"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/rules"
)

// RuleListRule applies the rules stored in a rules.RuleRepository (2.x
// rule table): manual allows and bans, and the temporary bans of
// challenged visitors.
//
// An allowed IP skips every later stage. A banned IP is denied. A
// temporarily banned IP is challenged; with an Escalation, each request it
// sends while banned counts as an attempt, and enough attempts in quick
// succession turn the ban permanent (2.x "failed attempts in a row").
// Without one, the default as in 2.x, a temporary ban never escalates.
//
// Cost: one primary key lookup per request, plus one write per request
// from a temporarily banned visitor when escalation is on. Context:
// retry_after (seconds) for bans that expire, and
// inspection.ContextStoredRule on every deny and challenge, so
// rules.TemporaryBans knows the visitor already has a rule without
// looking it up again.
type RuleListRule struct {
	rules      rules.RuleRepository
	clock      contracts.Clock
	escalation *rules.Escalation
}

var _ inspection.DescribedStage = (*RuleListRule)(nil)

// NewRuleListRule returns the rule; escalation may be nil (never
// escalate).
func NewRuleListRule(repository rules.RuleRepository, clock contracts.Clock, escalation *rules.Escalation) *RuleListRule {
	return &RuleListRule{rules: repository, clock: clock, escalation: escalation}
}

// Describe says what the rule is.
func (*RuleListRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "rule_list",
		Name:        "Stored rules",
		Description: "Applies the allows and bans stored in the database: those made on the Rules page, with the API or shieldon:ban, and the temporary bans of challenged visitors. An allowed address skips every later stage, a banned one is denied, and a temporarily banned one is challenged until the ban ends or it passes the CAPTCHA. One database lookup per request.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionAllow, enums.ActionDeny, enums.ActionChallenge},
		Cost:        enums.StageCostDatabase,
		Settings:    []string{"bans."},
	}
}

// Inspect applies the visitor's stored rule.
func (r *RuleListRule) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	rule, err := r.rules.Find(ctx, visitor.IP())
	if err != nil || rule == nil {
		return nil, err
	}
	switch rule.Type() {
	case enums.RuleTypeAllow:
		return inspection.Allow(enums.ReasonIPAllowed, "rule list"), nil
	case enums.RuleTypeDeny:
		return inspection.Deny(rule.Reason(), "rule list", r.context(*rule), nil), nil
	}
	return r.temporaryDeny(ctx, *rule)
}

func (r *RuleListRule) temporaryDeny(ctx context.Context, rule rules.Rule) (*inspection.Verdict, error) {
	if r.escalation != nil {
		attempts, err := r.rules.RecordAttempt(ctx, rule.IP(), r.escalation.Within(), r.escalation.ResetAfter())
		if err != nil {
			return nil, err
		}
		// Escalate only turns a temporary ban that is still stored into a
		// permanent one: a rule lifted or replaced since Find stays as it
		// is, and this request is only challenged.
		if attempts >= r.escalation.Attempts() {
			escalated, err := r.rules.Escalate(ctx, rule.IP())
			if err != nil {
				return nil, err
			}
			if escalated {
				return inspection.Deny(rule.Reason(), fmt.Sprintf("rule list, escalated after %d attempts", attempts), map[string]any{
					inspection.ContextStoredRule: string(enums.RuleTypeDeny),
					inspection.ContextEscalated:  attempts,
				}, nil), nil
			}
		}
	}
	return inspection.Challenge(rule.Reason(), "rule list", r.context(rule)), nil
}

func (r *RuleListRule) context(rule rules.Rule) map[string]any {
	facts := map[string]any{inspection.ContextStoredRule: string(rule.Type())}
	if seconds, ok := rule.SecondsLeft(r.clock.Now()); ok {
		facts[inspection.ContextRetryAfter] = int(seconds)
	}
	return facts
}
