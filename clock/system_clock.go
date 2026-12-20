package clock

import "time"

// System reads the system time. Its zero value is ready to use.
type System struct{}

// Now returns the current time.
func (System) Now() time.Time { return time.Now() }
