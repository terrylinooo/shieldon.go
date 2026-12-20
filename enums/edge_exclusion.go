package enums

// EdgeExclusion is why a ban was left out of what an edge firewall is told
// to block.
type EdgeExclusion string

const (
	// EdgeExclusionReserved: a private, loopback, documentation or other
	// special-purpose range, never routed to the site from the internet.
	EdgeExclusionReserved EdgeExclusion = "reserved"
	// EdgeExclusionNeverBlock: one of the addresses configured never to be
	// blocked, such as the server's own.
	EdgeExclusionNeverBlock EdgeExclusion = "never_block"
	// EdgeExclusionAllowed: on the allow list.
	EdgeExclusionAllowed EdgeExclusion = "allowed"
	// EdgeExclusionTrustedBot: a search engine or social network crawler
	// verified by DNS.
	EdgeExclusionTrustedBot EdgeExclusion = "trusted_bot"
	// EdgeExclusionUnsupported: the edge firewall cannot hold it.
	EdgeExclusionUnsupported EdgeExclusion = "unsupported"
)

// EdgeExclusions returns every EdgeExclusion in declaration order.
func EdgeExclusions() []EdgeExclusion {
	return []EdgeExclusion{
		EdgeExclusionReserved, EdgeExclusionNeverBlock, EdgeExclusionAllowed,
		EdgeExclusionTrustedBot, EdgeExclusionUnsupported,
	}
}

// ParseEdgeExclusion returns the EdgeExclusion whose value is s.
func ParseEdgeExclusion(s string) (EdgeExclusion, bool) { return parse(s, EdgeExclusions()) }
