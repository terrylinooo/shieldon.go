package edge

// DesiredSet is what one edge firewall should hold, as DesiredBlocklist
// worked it out (PHP DesiredSet).
type DesiredSet struct {
	// Entries are the most recent bans first, as the provider stores
	// them, at most the cap.
	Entries []Entry
	// Excluded counts the bans left out, by enums.EdgeExclusion value, in
	// the order they were first left out; once the cap is reached, of the
	// bans examined only.
	Excluded []ExclusionCount
	// OverCap counts the oldest bans, past the cap and not examined: an
	// upper bound of those left out for the cap, as some would have been
	// excluded anyway.
	OverCap int
}
