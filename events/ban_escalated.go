package events

import (
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// BanEscalated is dispatched when a temporarily banned visitor kept sending
// requests and their ban became permanent (2.x notified on this "failed
// attempts in a row" event). The address stays banned until an
// administrator lifts it.
type BanEscalated struct {
	Visitor *inspection.Visitor
	// Reason is why the visitor was banned in the first place.
	Reason enums.Reason
	// Attempts is the quick attempts that made the ban permanent.
	Attempts   int
	OccurredAt time.Time
}
