package enums

// Action is what the firewall decides to do with a visitor.
type Action string

const (
	ActionAllow     Action = "allow"
	ActionDeny      Action = "deny"
	ActionChallenge Action = "challenge"
	ActionQueue     Action = "queue"
)

// Actions returns every Action in declaration order.
func Actions() []Action {
	return []Action{ActionAllow, ActionDeny, ActionChallenge, ActionQueue}
}

// ParseAction returns the Action whose value is s.
func ParseAction(s string) (Action, bool) { return parse(s, Actions()) }
