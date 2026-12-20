// Package dispatch is a minimal event dispatcher for setups without a
// framework (src/Core/Dispatch in PHP, a PSR-14 dispatcher).
package dispatch

import (
	"context"
	"reflect"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// Listener is one listener registered for the events of one type; build it
// with On.
type Listener struct {
	key     reflect.Type
	matches func(event any) bool
	call    func(ctx context.Context, event any) error
}

// On registers fn for the events that are a T: of that type or, when T is
// an interface, of any type implementing it.
//
// Types are matched exactly. Shieldon dispatches its events by pointer
// (&events.CountersReset{...}), so register the pointer type:
//
//	dispatch.On(func(ctx context.Context, e *events.CountersReset) error { ... })
//
// On[events.CountersReset] (the value type) compiles but never hears a
// *events.CountersReset.
func On[T any](fn func(ctx context.Context, event T) error) Listener {
	return Listener{
		key: reflect.TypeFor[T](),
		matches: func(event any) bool {
			_, ok := event.(T)
			return ok
		},
		call: func(ctx context.Context, event any) error { return fn(ctx, event.(T)) },
	}
}

type group struct {
	matches   func(event any) bool
	listeners []Listener
}

// EventDispatcher calls the listeners registered for an event's type. It
// implements contracts.EventDispatcher, so pass it to the firewall and the
// actions. It is safe for concurrent use once built.
//
// The listeners of one type run in the order given, and the types in the
// order they first appear: with On[A](a1), On[B](b1), On[A](a2), an event
// that is both an A and a B reaches a1, a2, then b1. Join the alerts'
// listeners and your own into one list to hear them all. The first error a
// listener returns stops the dispatch and reaches the caller.
type EventDispatcher struct {
	groups []group
}

var _ contracts.EventDispatcher = (*EventDispatcher)(nil)

// New returns a dispatcher for the listeners.
func New(listeners ...Listener) *EventDispatcher {
	d := &EventDispatcher{}
	index := map[reflect.Type]int{}
	for _, l := range listeners {
		i, ok := index[l.key]
		if !ok {
			i = len(d.groups)
			index[l.key] = i
			d.groups = append(d.groups, group{matches: l.matches})
		}
		d.groups[i].listeners = append(d.groups[i].listeners, l)
	}
	return d
}

// Dispatch hands event to its listeners. A contracts.StoppableEvent that
// says its propagation stopped reaches no further listener.
func (d *EventDispatcher) Dispatch(ctx context.Context, event any) error {
	stoppable, _ := event.(contracts.StoppableEvent)
	for _, g := range d.groups {
		if !g.matches(event) {
			continue
		}
		for _, l := range g.listeners {
			if stoppable != nil && stoppable.IsPropagationStopped() {
				return nil
			}
			if err := l.call(ctx, event); err != nil {
				return err
			}
		}
	}
	return nil
}
