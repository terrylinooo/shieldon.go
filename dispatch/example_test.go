package dispatch_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/events"
)

// Register listeners for the pointer types: Shieldon dispatches its events
// by pointer.
func ExampleOn() {
	d := dispatch.New(
		dispatch.On(func(_ context.Context, e *events.CountersReset) error {
			fmt.Println("counters reset for", e.IP)
			return nil
		}),
	)
	_ = d.Dispatch(context.Background(), &events.CountersReset{IP: "192.0.2.1"})
	// Output: counters reset for 192.0.2.1
}

// A listener for an event's value type does not hear the pointer the
// firewall dispatches; this pins the documented behaviour of On.
func TestAValueTypeListenerDoesNotHearAPointerEvent(t *testing.T) {
	heard := false
	d := dispatch.New(dispatch.On(func(context.Context, events.CountersReset) error {
		heard = true
		return nil
	}))
	if err := d.Dispatch(context.Background(), &events.CountersReset{IP: "192.0.2.1"}); err != nil || heard {
		t.Errorf("heard = %v, err = %v; want the value-type listener skipped", heard, err)
	}
}
