package edge

import (
	"time"

	"github.com/terrylinooo/shieldon.go/edge/edgeresult"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

// Entry is one address or CIDR range on an edge firewall's blocklist (PHP
// EdgeEntry). It is declared in package edgeresult; see edgeresult.Entry.
type Entry = edgeresult.Entry

// NewEntry returns the entry for an address or CIDR range. reason may be
// "" and since the zero time (unknown). It returns an error wrapping
// ipnet.ErrInvalidRange when rangeText is not an address or range.
func NewEntry(rangeText string, reason enums.Reason, since time.Time) (Entry, error) {
	return edgeresult.NewEntry(rangeText, reason, since)
}

// EntryFromRule returns the entry for a stored ban: its address, reason and
// creation time (for an escalated ban, when it became permanent).
func EntryFromRule(rule rules.Rule) Entry { return edgeresult.EntryFromRule(rule) }
