package enums

// RuleType is what a stored rule does to the visitors of its IP address.
type RuleType string

const (
	// RuleTypeAllow lets the visitor through and skips every later stage.
	// 2.x: action 1.
	RuleTypeAllow RuleType = "allow"
	// RuleTypeDeny refuses the visitor. 2.x: action 0.
	RuleTypeDeny RuleType = "deny"
	// RuleTypeTemporaryDeny challenges the visitor; passing the challenge
	// lifts the ban. Repeated attempts while banned escalate it to Deny.
	// 2.x: action 2.
	RuleTypeTemporaryDeny RuleType = "temporary_deny"
)

// RuleTypes returns every RuleType in declaration order.
func RuleTypes() []RuleType { return []RuleType{RuleTypeAllow, RuleTypeDeny, RuleTypeTemporaryDeny} }

// ParseRuleType returns the RuleType whose value is s.
func ParseRuleType(s string) (RuleType, bool) { return parse(s, RuleTypes()) }
