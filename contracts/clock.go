package contracts

import "time"

// Clock is the source of the current time for everything time-based in
// Shieldon (PHP Contracts\Clock, a PSR-20 clock). Tests use clock.Frozen.
type Clock interface {
	Now() time.Time
}
