package alerts

import (
	"fmt"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// Suppressed is the alerts of one kind a Throttle held back, from the
// start of the first window that held one back to the end of the last
// (PHP Suppressed).
type Suppressed struct {
	kind  enums.AlertKind
	count int
	from  time.Time
	until time.Time
}

// NewSuppressed returns the summary of count alerts of kind, held back
// from from (when the first of the windows opened) until until (when the
// last of them closed). It returns an error wrapping ErrInvalidArgument
// for a count below one.
func NewSuppressed(kind enums.AlertKind, count int, from, until time.Time) (Suppressed, error) {
	if count < 1 {
		return Suppressed{}, fmt.Errorf("%w: %s", ErrInvalidArgument, fmt.Sprintf("A summary counts at least one alert held back, %d given.", count))
	}
	return Suppressed{kind: kind, count: count, from: from, until: until}, nil
}

// Kind returns the kind of the alerts held back.
func (s Suppressed) Kind() enums.AlertKind { return s.kind }

// Count returns how many were held back, at least one.
func (s Suppressed) Count() int { return s.count }

// From returns when the first of the windows opened.
func (s Suppressed) From() time.Time { return s.from }

// Until returns when the last of the windows closed.
func (s Suppressed) Until() time.Time { return s.until }
