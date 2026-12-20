package enums

// StageCost is what running a stage costs on each request it sees, from
// cheapest to dearest. The order judge and the panel's dry run read it.
type StageCost string

const (
	// StageCostMemory: reads the request only, in memory, and keeps
	// nothing. Such a stage has no side effect, so a dry run may run it.
	StageCostMemory StageCost = "memory"
	// StageCostDatabase: one lookup in the database per request.
	StageCostDatabase StageCost = "database"
	// StageCostCounters: writes to the counter store per request (the
	// filters).
	StageCostCounters StageCost = "counters"
	// StageCostDNS: may make DNS lookups, which can block for the
	// resolver's timeout.
	StageCostDNS StageCost = "dns"
)

// StageCosts returns every StageCost in declaration order.
func StageCosts() []StageCost {
	return []StageCost{StageCostMemory, StageCostDatabase, StageCostCounters, StageCostDNS}
}

// ParseStageCost returns the StageCost whose value is s.
func ParseStageCost(s string) (StageCost, bool) { return parse(s, StageCosts()) }

// Rank returns how dear the cost is next to the others: a stage with a
// higher rank placed before a cheaper one that could have decided first
// costs for nothing. An unknown cost ranks as the dearest.
func (c StageCost) Rank() int {
	switch c {
	case StageCostMemory:
		return 0
	case StageCostDatabase:
		return 1
	case StageCostCounters:
		return 2
	}
	return 3
}
