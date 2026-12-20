package clock

import (
	"sync"
	"time"
)

// Frozen is a clock that only moves when told to. Meant for tests. It is
// safe for concurrent use.
type Frozen struct {
	mu  sync.Mutex
	now time.Time
}

// NewFrozen returns a clock stopped at now.
func NewFrozen(now time.Time) *Frozen { return &Frozen{now: now} }

// NewFrozenAt returns a clock stopped at the Unix time ts (PHP
// new FrozenClock(int), whose default is 0).
func NewFrozenAt(ts int64) *Frozen { return NewFrozen(At(ts)) }

// Now returns the time the clock stands at.
func (c *Frozen) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Set moves the clock to now.
func (c *Frozen) Set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = now
}

// SetUnix moves the clock to the Unix time ts.
func (c *Frozen) SetUnix(ts int64) { c.Set(At(ts)) }

// Advance moves the clock by d, backwards when d is negative.
func (c *Frozen) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
