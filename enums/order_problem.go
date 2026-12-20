package enums

// OrderProblem is what the order judge (pipeline.OrderJudge) finds wrong
// with an order of the inspection pipeline. A finding names the stage it is
// about and, when another stage causes it, that one ("other").
type OrderProblem string

const (
	// OrderProblemAllowAfterFilter: one of Shieldon's stages that allow (the
	// IP rule, the stored rules, the trusted crawlers) runs after a filter.
	// Error.
	OrderProblemAllowAfterFilter OrderProblem = "allow_after_filter"
	// OrderProblemCustomAllowAfterFilter: a component or an app stage that
	// allows runs after a filter. Warning.
	OrderProblemCustomAllowAfterFilter OrderProblem = "custom_allow_after_filter"
	// OrderProblemManualRulesShadowed: the stored rules run after a stage
	// that denies or challenges, other than the IP rule. Error.
	OrderProblemManualRulesShadowed OrderProblem = "manual_rules_shadowed"
	// OrderProblemBansSkipped: one of Shieldon's stages that allow, other
	// than the IP rule, runs before the stored rules. Error.
	OrderProblemBansSkipped OrderProblem = "bans_skipped"
	// OrderProblemCustomBansSkipped: a component or an app stage that allows
	// runs before the stored rules. Warning.
	OrderProblemCustomBansSkipped OrderProblem = "custom_bans_skipped"
	// OrderProblemAllowListShadowed: the IP rule runs after a stage that
	// denies or challenges, other than the stored rules. Error.
	OrderProblemAllowListShadowed OrderProblem = "allow_list_shadowed"
	// OrderProblemBansOverAllowList: the stored rules run before the IP
	// rule. Warning.
	OrderProblemBansOverAllowList OrderProblem = "bans_over_allow_list"
	// OrderProblemCustomAllowBeforeIP: a component or an app stage that
	// allows runs before the IP rule. Warning.
	OrderProblemCustomAllowBeforeIP OrderProblem = "custom_allow_before_ip"
	// OrderProblemCrawlersBlocked: a stage that denies or challenges, other
	// than the IP rule and the stored rules, runs before the trusted
	// crawlers. Warning.
	OrderProblemCrawlersBlocked OrderProblem = "crawlers_blocked"
	// OrderProblemBanBeforeAllow: a stage that asks for bans runs before a
	// stage that can allow other than the IP rule and the stored rules.
	// Warning.
	OrderProblemBanBeforeAllow OrderProblem = "ban_before_allow"
	// OrderProblemDenyAfterFilter: a stage that denies or challenges, not a
	// filter, runs after a filter. Warning.
	OrderProblemDenyAfterFilter OrderProblem = "deny_after_filter"
	// OrderProblemCostlyBeforeCheap: a dear stage (DNS lookups) runs before a
	// cheaper one that denies. Warning.
	OrderProblemCostlyBeforeCheap OrderProblem = "costly_before_cheap"
	// OrderProblemSessionLimitUnguarded: the online limit runs without the
	// frequency filter in front of it. Warning.
	OrderProblemSessionLimitUnguarded OrderProblem = "session_limit_unguarded"
	// OrderProblemStoredRulesOff: the stored rules are switched off while
	// temporary bans are on. Warning.
	OrderProblemStoredRulesOff OrderProblem = "stored_rules_off"
	// OrderProblemNothingEnabled: every stage is switched off. Warning.
	OrderProblemNothingEnabled OrderProblem = "nothing_enabled"
)

// OrderProblems returns every OrderProblem in declaration order.
func OrderProblems() []OrderProblem {
	return []OrderProblem{
		OrderProblemAllowAfterFilter, OrderProblemCustomAllowAfterFilter,
		OrderProblemManualRulesShadowed, OrderProblemBansSkipped, OrderProblemCustomBansSkipped,
		OrderProblemAllowListShadowed, OrderProblemBansOverAllowList, OrderProblemCustomAllowBeforeIP,
		OrderProblemCrawlersBlocked, OrderProblemBanBeforeAllow, OrderProblemDenyAfterFilter,
		OrderProblemCostlyBeforeCheap, OrderProblemSessionLimitUnguarded, OrderProblemStoredRulesOff,
		OrderProblemNothingEnabled,
	}
}

// ParseOrderProblem returns the OrderProblem whose value is s.
func ParseOrderProblem(s string) (OrderProblem, bool) { return parse(s, OrderProblems()) }

// Severity returns how serious the finding is.
func (p OrderProblem) Severity() FindingSeverity {
	switch p {
	case OrderProblemAllowAfterFilter, OrderProblemManualRulesShadowed, OrderProblemBansSkipped, OrderProblemAllowListShadowed:
		return FindingSeverityError
	}
	return FindingSeverityWarning
}

// NeedsConfirmation reports whether an order with this finding loosens the
// firewall so much that saving it needs a recent password confirmation:
// nothing runs, nothing acts on the bans, or a component or an app stage
// lets visitors past the bans or past the IP deny list.
func (p OrderProblem) NeedsConfirmation() bool {
	switch p {
	case OrderProblemCustomBansSkipped, OrderProblemCustomAllowBeforeIP, OrderProblemStoredRulesOff, OrderProblemNothingEnabled:
		return true
	}
	return false
}
