package contracts

import "context"

// EventDispatcher hands events to their listeners (the PSR-14
// EventDispatcherInterface in PHP). Events are passed by pointer, so a
// listener may change them; what a listener returns as an error reaches
// the caller.
type EventDispatcher interface {
	Dispatch(ctx context.Context, event any) error
}

// StoppableEvent is an event that can tell a dispatcher to call no further
// listeners (PSR-14 StoppableEventInterface).
type StoppableEvent interface {
	IsPropagationStopped() bool
}
