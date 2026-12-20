package events

import "github.com/terrylinooo/shieldon.go/rules"

// IPBanned is dispatched when a ban is stored: by an administrator (the
// actions, stage 5), or automatically, through the Firewall, when a
// challenged visitor is banned for a while (rules.TemporaryBans) or a stage
// asked for a ban (rules.RequestedBans: the honeypot; the rule's Reason
// says which).
type IPBanned struct {
	// Rule is the ban as stored.
	Rule rules.Rule
	// Manual says whether an administrator banned the address.
	Manual bool
}
