package edgeresult

import (
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/rules"
)

// Entry is one address or CIDR range on an edge firewall's blocklist (PHP
// EdgeEntry).
//
// Entries are compared by CIDR, the canonical CIDR form, so "192.0.2.1",
// "192.0.2.1/32" and "::ffff:192.0.2.1" are one entry. Reason and Since
// come from the ban the entry was built from; an entry read back from a
// provider has neither ("" and the zero time).
type Entry struct {
	cidr   string
	family enums.IPFamily
	reason enums.Reason
	since  time.Time
}

// NewEntry returns the entry for an address or CIDR range. reason may be
// "" and since the zero time (unknown). It returns an error wrapping
// ipnet.ErrInvalidRange when rangeText is not an address or range.
func NewEntry(rangeText string, reason enums.Reason, since time.Time) (Entry, error) {
	parsed, err := ipnet.ParseRange(rangeText)
	if err != nil {
		return Entry{}, err
	}
	e := Entry{cidr: parsed.CIDR(), family: enums.IPFamilyV6, reason: reason}
	if parsed.IsIPv4() {
		e.family = enums.IPFamilyV4
	}
	if !since.IsZero() {
		e.since = clock.Truncate(since)
	}
	return e, nil
}

// EntryFromRule returns the entry for a stored ban: its address, reason and
// creation time (for an escalated ban, when it became permanent).
func EntryFromRule(rule rules.Rule) Entry {
	// A rule's address is valid and canonical, so it always parses.
	e, _ := NewEntry(rule.IP(), rule.Reason(), rule.CreatedAt())
	return e
}

// CIDR returns the canonical CIDR form: "192.0.2.1/32", "2001:db8::/48".
func (e Entry) CIDR() string { return e.cidr }

// Family returns the address family.
func (e Entry) Family() enums.IPFamily { return e.family }

// Reason returns the ban's reason, or "" when unknown.
func (e Entry) Reason() enums.Reason { return e.reason }

// Since returns when the ban began, to the second, or the zero time when
// unknown.
func (e Entry) Since() time.Time { return e.since }

// Range returns the entry as a range.
func (e Entry) Range() ipnet.IPRange {
	// The CIDR came from ParseRange, so it parses again.
	r, _ := ipnet.ParseRange(e.cidr)
	return r
}

// IsSingleAddress reports whether the entry is one address.
func (e Entry) IsSingleAddress() bool { return e.Range().IsSingleAddress() }

// Notation returns the address alone for a single address ("192.0.2.1"),
// the CIDR form otherwise: what most providers take.
func (e Entry) Notation() string {
	if e.IsSingleAddress() {
		address, _, _ := strings.Cut(e.cidr, "/")
		return address
	}
	return e.cidr
}
