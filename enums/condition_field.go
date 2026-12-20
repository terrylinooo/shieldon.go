package enums

// ConditionField is what part of the request a condition of a component
// reads.
type ConditionField string

const (
	// ConditionFieldPath is the path, decoded, with a leading slash and
	// without the query string.
	ConditionFieldPath ConditionField = "path"
	// ConditionFieldMethod is the HTTP method, such as GET.
	ConditionFieldMethod ConditionField = "method"
	// ConditionFieldHeader is a header, by name.
	ConditionFieldHeader    ConditionField = "header"
	ConditionFieldUserAgent ConditionField = "user_agent"
	// ConditionFieldIP is the client IP, against an address or a CIDR range.
	ConditionFieldIP ConditionField = "ip"
)

// ConditionFields returns every ConditionField in declaration order.
func ConditionFields() []ConditionField {
	return []ConditionField{
		ConditionFieldPath, ConditionFieldMethod, ConditionFieldHeader,
		ConditionFieldUserAgent, ConditionFieldIP,
	}
}

// ParseConditionField returns the ConditionField whose value is s.
func ParseConditionField(s string) (ConditionField, bool) { return parse(s, ConditionFields()) }

// Operators returns the operators the field takes; the first is the one a
// form offers first. An unknown field takes none.
func (f ConditionField) Operators() []ConditionOperator {
	switch f {
	case ConditionFieldPath:
		return []ConditionOperator{ConditionOperatorPrefix, ConditionOperatorEquals, ConditionOperatorGlob}
	case ConditionFieldMethod:
		return []ConditionOperator{ConditionOperatorEquals}
	case ConditionFieldHeader:
		return []ConditionOperator{ConditionOperatorPresent, ConditionOperatorEquals, ConditionOperatorContains}
	case ConditionFieldUserAgent:
		return []ConditionOperator{ConditionOperatorContains, ConditionOperatorEquals}
	case ConditionFieldIP:
		return []ConditionOperator{ConditionOperatorInRange}
	}
	return nil
}
