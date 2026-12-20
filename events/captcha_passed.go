package events

import "github.com/terrylinooo/shieldon.go/inspection"

// CaptchaPassed is dispatched when a visitor solves a challenge's CAPTCHA
// (actions.ResolveChallenge).
type CaptchaPassed struct {
	Visitor *inspection.Visitor
	// BanLifted says whether a temporary ban of the visitor was deleted.
	BanLifted bool
}
