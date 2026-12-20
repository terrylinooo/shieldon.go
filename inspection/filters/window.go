package filters

import (
	"context"
	"fmt"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// Window is a fixed time window aligned to the Unix epoch, counted in a
// contracts.CounterStore (PHP @internal; exported here because
// checks.TrustedBotRule uses it too).
//
// The window number is part of the key, so each window starts from zero
// whether or not the store has expired the previous counter yet.
type Window struct {
	counters contracts.CounterStore
	clock    contracts.Clock
	seconds  int
}

// NewWindow returns a window of seconds. It returns an error wrapping
// ErrInvalidArgument when seconds is below one.
func NewWindow(counters contracts.CounterStore, clock contracts.Clock, seconds int) (*Window, error) {
	if seconds < 1 {
		return nil, invalid("A window must last at least one second, %d given.", seconds)
	}
	return &Window{counters: counters, clock: clock, seconds: seconds}, nil
}

// Seconds returns the window's length.
func (w *Window) Seconds() int { return w.seconds }

// Hit counts one hit for subject and returns the hits so far in this
// window and the seconds until the window closes.
func (w *Window) Hit(ctx context.Context, name, subject string) (hits, retryAfter int, err error) {
	now := w.clock.Now().Unix()
	index := now / int64(w.seconds)
	hits, err = w.counters.Increment(ctx, w.key(name, subject, index), w.seconds)
	return hits, int((index+1)*int64(w.seconds) - now), err
}

// Forget starts the count of subject in the current window over.
func (w *Window) Forget(ctx context.Context, name, subject string) error {
	return w.counters.Forget(ctx, w.key(name, subject, w.clock.Now().Unix()/int64(w.seconds)))
}

func (w *Window) key(name, subject string, index int64) string {
	return fmt.Sprintf("shieldon:%s:%d:%d:%s", name, w.seconds, index, subject)
}
