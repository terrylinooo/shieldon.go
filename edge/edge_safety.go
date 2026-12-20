package edge

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// TrustedBotFunc tells whether a single address is a verified crawler,
// such as (*checks.TrustedBotRule).IsVerified.
type TrustedBotFunc func(ctx context.Context, ip string) (bool, error)

// Safety holds the addresses an edge firewall must never be told to
// block, whatever the firewall decided about them (PHP EdgeSafety):
//
//   - special-purpose ranges (ipnet.ReservedRanges): private, loopback,
//     link-local, documentation, multicast and the like. Pushed to the
//     edge they would block nothing from the internet, or something of
//     your own;
//   - never-block addresses and ranges you list, such as the server's own
//     addresses, its load balancers or the office;
//   - the allow list (IPRule's allow); a ban of an allowed address is a
//     mistake the edge must not repeat for every visitor;
//   - a verified crawler (TrustedBotFunc).
//
// An entry is refused when it shares any address with one of them, so a
// range a driver widened an address to never covers a protected address.
type Safety struct {
	reserved     []ipnet.IPRange
	neverBlock   []ipnet.IPRange
	allowed      []ipnet.IPRange
	isTrustedBot TrustedBotFunc
}

// NewSafety returns the safety checks with neverBlock and allowed
// (addresses and CIDR ranges) and isTrustedBot (nil for none). It returns
// an *InvalidSettingError (key "never_block" or "allowed") when an entry
// is not an address or range.
func NewSafety(neverBlock, allowed []string, isTrustedBot TrustedBotFunc) (*Safety, error) {
	s := &Safety{isTrustedBot: isTrustedBot}
	for _, text := range ipnet.ReservedRanges() {
		// The reserved ranges are valid; ipnet's tests parse every one.
		r, _ := ipnet.ParseRange(text)
		s.reserved = append(s.reserved, r)
	}
	var err error
	if s.neverBlock, err = safetyRanges(neverBlock, "never_block"); err != nil {
		return nil, err
	}
	if s.allowed, err = safetyRanges(allowed, "allowed"); err != nil {
		return nil, err
	}
	return s, nil
}

// Exclusion returns why entry must not be pushed, or "" when it may be. It
// returns the error of isTrustedBot.
func (s *Safety) Exclusion(ctx context.Context, entry Entry) (enums.EdgeExclusion, error) {
	r := entry.Range()
	switch {
	case overlapsAny(r, s.reserved):
		return enums.EdgeExclusionReserved, nil
	case overlapsAny(r, s.neverBlock):
		return enums.EdgeExclusionNeverBlock, nil
	case overlapsAny(r, s.allowed):
		return enums.EdgeExclusionAllowed, nil
	}
	if s.isTrustedBot != nil && r.IsSingleAddress() {
		trusted, err := s.isTrustedBot(ctx, entry.Notation())
		if err != nil {
			return "", err
		}
		if trusted {
			return enums.EdgeExclusionTrustedBot, nil
		}
	}
	return "", nil
}

func overlapsAny(r ipnet.IPRange, ranges []ipnet.IPRange) bool {
	for _, other := range ranges {
		if r.Overlaps(other) {
			return true
		}
	}
	return false
}

func safetyRanges(entries []string, key string) ([]ipnet.IPRange, error) {
	ranges := make([]ipnet.IPRange, 0, len(entries))
	for _, entry := range entries {
		r, err := ipnet.ParseRange(entry)
		if err != nil {
			return nil, invalidSetting(key, `Every entry of %s must be an IP address or CIDR range, "%s" given.`, key, entry)
		}
		ranges = append(ranges, r)
	}
	return ranges, nil
}
