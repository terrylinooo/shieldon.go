package enums

// ComponentAction is what a component built in the panel does with a
// request that matches it.
type ComponentAction string

const (
	// ComponentActionAllow lets it through, skipping every later stage.
	ComponentActionAllow ComponentAction = "allow"
	// ComponentActionDeny refuses it.
	ComponentActionDeny ComponentAction = "deny"
	// ComponentActionChallenge shows the CAPTCHA (and bans the address for a
	// while, as any challenge does).
	ComponentActionChallenge ComponentAction = "challenge"
)

// ComponentActions returns every ComponentAction in declaration order.
func ComponentActions() []ComponentAction {
	return []ComponentAction{ComponentActionAllow, ComponentActionDeny, ComponentActionChallenge}
}

// ParseComponentAction returns the ComponentAction whose value is s.
func ParseComponentAction(s string) (ComponentAction, bool) { return parse(s, ComponentActions()) }

// Verdict returns the Action of the verdict the component gives. The values
// are the same strings.
func (a ComponentAction) Verdict() Action { return Action(a) }
