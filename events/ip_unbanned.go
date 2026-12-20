package events

import "github.com/terrylinooo/shieldon.go/rules"

// IPUnbanned is dispatched when an administrator lifts a ban
// (actions.UnbanIP).
type IPUnbanned struct {
	// Rule is the ban that was deleted.
	Rule rules.Rule
}
