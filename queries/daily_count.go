package queries

import "time"

// DailyCount is how many log entries fell in the 24 hours from Since (PHP
// DailyCount).
type DailyCount struct {
	Since time.Time
	Count int
}
