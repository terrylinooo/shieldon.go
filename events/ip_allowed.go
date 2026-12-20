package events

import "github.com/terrylinooo/shieldon.go/rules"

// IPAllowed is dispatched when an administrator allows an IP address
// (actions.AllowIP).
type IPAllowed struct {
	// Rule is the allow as stored.
	Rule rules.Rule
}
