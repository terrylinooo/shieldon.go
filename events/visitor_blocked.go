package events

import (
	"time"

	"github.com/terrylinooo/shieldon.go/inspection"
)

// VisitorBlocked is dispatched when a visitor receives any verdict other
// than allow.
//
// Listeners that log it should keep OccurredAt: a listener that queues its
// work runs later than the request it records.
type VisitorBlocked struct {
	Visitor    *inspection.Visitor
	Verdict    *inspection.Verdict
	OccurredAt time.Time
}
