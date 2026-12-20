package fakes

import "context"

// RecordingDispatcher is a contracts.EventDispatcher that keeps every
// dispatched event.
type RecordingDispatcher struct {
	Events []any
}

// Dispatch records event.
func (d *RecordingDispatcher) Dispatch(_ context.Context, event any) error {
	d.Events = append(d.Events, event)
	return nil
}
