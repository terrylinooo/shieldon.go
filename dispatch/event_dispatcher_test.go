package dispatch

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// countable stands for a PHP interface (Countable); arrayObject implements
// it, as PHP's ArrayObject does. Go has no subclasses, so "a class and its
// parents" becomes "a type and the interfaces it implements".
type countable interface{ Count() int }

type arrayObject struct{ items []int }

func (a *arrayObject) Count() int { return len(a.items) }

type unrelated struct{}

func record(calls *[]string, name string) func(context.Context, any) error {
	return func(context.Context, any) error {
		*calls = append(*calls, name)
		return nil
	}
}

func TestCallsTheListenersOfTheEventsTypeAndItsInterfacesInOrder(t *testing.T) {
	var calls []string
	event := &arrayObject{}
	d := New(
		On(func(ctx context.Context, e *arrayObject) error { return record(&calls, "first")(ctx, e) }),
		On(func(ctx context.Context, e *arrayObject) error { return record(&calls, "second")(ctx, e) }),
		On(func(ctx context.Context, e countable) error { return record(&calls, "interface")(ctx, e) }),
		On(func(ctx context.Context, e *unrelated) error { return record(&calls, "unrelated")(ctx, e) }),
	)
	if err := d.Dispatch(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if want := []string{"first", "second", "interface"}; !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

type stoppable struct{ calls int }

func (s *stoppable) IsPropagationStopped() bool { return s.calls >= 1 }

func TestStopsWhenAStoppableEventSaysSo(t *testing.T) {
	event := &stoppable{}
	listener := On(func(_ context.Context, e *stoppable) error {
		e.calls++
		return nil
	})
	if err := New(listener, listener).Dispatch(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if event.calls != 1 {
		t.Errorf("calls = %d, want 1", event.calls)
	}
}

func TestDoesNothingWithoutListeners(t *testing.T) {
	if err := New().Dispatch(context.Background(), &unrelated{}); err != nil {
		t.Fatal(err)
	}
}

func TestRunsATypesListenersInOrderAndTheTypesInTheOrderTheyFirstAppear(t *testing.T) {
	var calls []string
	alerts := []Listener{On(func(ctx context.Context, e *arrayObject) error { return record(&calls, "alerts")(ctx, e) })}
	counts := []Listener{On(func(ctx context.Context, e countable) error { return record(&calls, "count")(ctx, e) })}
	logs := []Listener{On(func(ctx context.Context, e *arrayObject) error { return record(&calls, "log")(ctx, e) })}

	all := slices.Concat(alerts, counts, logs)
	if err := New(all...).Dispatch(context.Background(), &arrayObject{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"alerts", "log", "count"}; !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

func TestAListenerErrorReachesTheCallerAndStopsTheDispatch(t *testing.T) {
	boom := errors.New("boom")
	var calls []string
	d := New(
		On(func(context.Context, *arrayObject) error { return boom }),
		On(func(ctx context.Context, e *arrayObject) error { return record(&calls, "after")(ctx, e) }),
	)
	if err := d.Dispatch(context.Background(), &arrayObject{}); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if len(calls) != 0 {
		t.Errorf("a listener ran after the error: %q", calls)
	}
}
