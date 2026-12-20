package alerts

import (
	"time"

	"github.com/terrylinooo/shieldon.go/events"
)

// Writer words the alerts about the firewall's bans (PHP
// Contracts\AlertWriter).
//
// This package ships Composer, in English unless you give it your own
// messages; implement Writer to word them some other way entirely. An
// error a method returns is reported as the "@writer" source, and nothing
// is sent for it.
type Writer interface {
	// ForBan returns the alert about a new ban.
	ForBan(event *events.IPBanned) (Alert, error)

	// ForEscalation returns the alert about a ban made permanent (PHP
	// forBan() with a BanEscalated event).
	ForEscalation(event *events.BanEscalated) (Alert, error)

	// Summary returns the summary of the alerts of one kind a Throttle
	// held back.
	Summary(suppressed Suppressed) (Alert, error)

	// Test returns a message to check that a channel works; its kind is
	// "".
	Test(now time.Time) (Alert, error)
}
