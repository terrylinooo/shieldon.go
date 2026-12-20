package enums

// ConditionOperator is how a condition of a component compares the part of
// the request it reads with its value. None of them takes a regular
// expression, so no condition can be slow to match whatever the request
// holds.
type ConditionOperator string

const (
	// ConditionOperatorEquals: exactly the value; case-insensitive for the
	// method and the user agent.
	ConditionOperatorEquals ConditionOperator = "equals"
	// ConditionOperatorPrefix: starts with the value.
	ConditionOperatorPrefix ConditionOperator = "prefix"
	// ConditionOperatorGlob: the value with "*" standing for any run of
	// characters, "/" included.
	ConditionOperatorGlob ConditionOperator = "glob"
	// ConditionOperatorContains: holds the value, case-insensitive.
	ConditionOperatorContains ConditionOperator = "contains"
	// ConditionOperatorPresent: the header is sent and not blank; takes no
	// value.
	ConditionOperatorPresent ConditionOperator = "present"
	// ConditionOperatorInRange: the address is the value, or inside the CIDR
	// range it names.
	ConditionOperatorInRange ConditionOperator = "in_range"
)

// ConditionOperators returns every ConditionOperator in declaration order.
func ConditionOperators() []ConditionOperator {
	return []ConditionOperator{
		ConditionOperatorEquals, ConditionOperatorPrefix, ConditionOperatorGlob,
		ConditionOperatorContains, ConditionOperatorPresent, ConditionOperatorInRange,
	}
}

// ParseConditionOperator returns the ConditionOperator whose value is s.
func ParseConditionOperator(s string) (ConditionOperator, bool) {
	return parse(s, ConditionOperators())
}
