package httpx

import "github.com/terrylinooo/shieldon.go/enums"

// ProxyRanges are the address ranges an edge network connects to the site
// from, as LoadEdgeRanges loaded them.
type ProxyRanges struct {
	Edge enums.TrustedEdge
	// Ranges are canonical CIDR ranges.
	Ranges []string
	// Updated is when the provider published them, as a date
	// ("2026-12-11").
	Updated string
	// Source is where they were taken from: a URL.
	Source string
	// Refreshed says whether they come from a refreshed file rather than
	// the ones Shieldon ships.
	Refreshed bool
	// Problem says why a refreshed file was not used, when there is one
	// that could not be read; "" otherwise.
	Problem string
	// Edited is when an administrator last changed the ranges by hand, as
	// a date; "" when they are the provider's list as it was taken.
	Edited string
}
