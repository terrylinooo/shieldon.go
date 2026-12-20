package events

import "github.com/terrylinooo/shieldon.go/rules"

// AllowRevoked is dispatched when an administrator takes back an allow
// (actions.RevokeAllow).
type AllowRevoked struct {
	// Rule is the allow that was deleted.
	Rule rules.Rule
}
