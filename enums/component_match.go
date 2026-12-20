package enums

// ComponentMatch is whether a component built in the panel needs every
// condition to hold, or one.
type ComponentMatch string

const (
	ComponentMatchAll ComponentMatch = "all"
	ComponentMatchAny ComponentMatch = "any"
)

// ComponentMatches returns every ComponentMatch in declaration order.
func ComponentMatches() []ComponentMatch {
	return []ComponentMatch{ComponentMatchAll, ComponentMatchAny}
}

// ParseComponentMatch returns the ComponentMatch whose value is s.
func ParseComponentMatch(s string) (ComponentMatch, bool) { return parse(s, ComponentMatches()) }
