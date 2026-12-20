package queries

import (
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// DashboardStats are the dashboard's figures at one moment; see Dashboard
// (PHP DashboardStats). The maps hold every rule type and every action
// (in PHP, arrays in the order of enums.RuleTypes and enums.Actions).
type DashboardStats struct {
	GeneratedAt time.Time
	// Days is how many days Period and Daily cover.
	Days int
	// Rules counts the active rules by type.
	Rules map[enums.RuleType]int
	// LastDay counts the logged entries of the last 24 hours by action.
	LastDay map[enums.Action]int
	// Period counts the logged entries of the last Days days by action.
	Period map[enums.Action]int
	// Daily counts the logged entries per 24 hours, oldest first.
	Daily []DailyCount
}
