package enums

// FindingSeverity is how serious a finding of the order judge is.
type FindingSeverity string

const (
	// FindingSeverityError: the order breaks what a stage promises; it is
	// refused.
	FindingSeverityError FindingSeverity = "error"
	// FindingSeverityWarning: the order works, but is questionable.
	FindingSeverityWarning FindingSeverity = "warning"
)

// FindingSeverities returns every FindingSeverity in declaration order.
func FindingSeverities() []FindingSeverity {
	return []FindingSeverity{FindingSeverityError, FindingSeverityWarning}
}

// ParseFindingSeverity returns the FindingSeverity whose value is s.
func ParseFindingSeverity(s string) (FindingSeverity, bool) { return parse(s, FindingSeverities()) }
