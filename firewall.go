package shieldon

import (
	"context"
	"fmt"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/rules"
)

// ErrNoPreviousVerdict is what InspectWith returns for a nil previous
// verdict (Go only: PHP's types rule it out). It wraps
// inspection.ErrInvalidArgument.
var ErrNoPreviousVerdict = fmt.Errorf("shieldon: no previous verdict: %w", inspection.ErrInvalidArgument)

// Firewall is the entry point every platform calls once per request.
//
// With rules.TemporaryBans (WithTemporaryBans), a challenged visitor is
// also banned for a while, so the stored rule (checks.RuleListRule) keeps
// challenging them on later requests, and the verdict returned says how
// long that ban lasts (inspection.ContextRetryAfter). With
// rules.RequestedBans (WithRequestedBans), a visitor denied by a stage that
// asks for a ban (the honeypot) is banned as it asks, and retry_after says
// until when.
//
// Events, for a blocked visitor only: events.IPBanned when a temporary or
// a requested ban is stored, events.BanEscalated when checks.RuleListRule
// made a ban permanent, then events.VisitorBlocked. A visitor let through
// costs no event and no clock read.
//
// A Firewall is safe for concurrent use when its pipeline, stores and
// dispatcher are.
type Firewall struct {
	pipeline      *inspection.InspectionPipeline
	events        contracts.EventDispatcher
	temporaryBans *rules.TemporaryBans
	clock         contracts.Clock
	requestedBans *rules.RequestedBans
}

// Option configures a Firewall.
type Option func(*Firewall)

// WithEvents dispatches the Firewall's events through d; without it none
// is dispatched.
func WithEvents(d contracts.EventDispatcher) Option {
	return func(f *Firewall) { f.events = d }
}

// WithTemporaryBans bans challenged visitors for a while.
func WithTemporaryBans(b *rules.TemporaryBans) Option {
	return func(f *Firewall) { f.temporaryBans = b }
}

// WithClock sets the clock the events' times are read from; clock.System
// by default.
func WithClock(c contracts.Clock) Option {
	return func(f *Firewall) { f.clock = c }
}

// WithRequestedBans stores the bans deny verdicts ask for.
func WithRequestedBans(b *rules.RequestedBans) Option {
	return func(f *Firewall) { f.requestedBans = b }
}

// NewFirewall returns a firewall running pipeline.
func NewFirewall(pipeline *inspection.InspectionPipeline, opts ...Option) *Firewall {
	f := &Firewall{pipeline: pipeline, clock: clock.System{}}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

// Inspect runs the pipeline on the visitor and settles the verdict:
// stores the bans it calls for and dispatches the events. An error from a
// stage, a store or a listener stops it and is returned with a nil
// verdict.
func (f *Firewall) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	verdict, err := f.pipeline.Inspect(ctx, visitor)
	if err != nil {
		return nil, err
	}
	return f.settle(ctx, visitor, verdict)
}

// InspectWith takes a second look by one stage at a visitor the pipeline
// already let through, when something the stage could not know then has
// come to light (the scanner probes: the route that was to serve the path
// answered 404). Only stage runs, so no other stage counts the request
// twice; a verdict it returns is stored, announced and dispatched as
// Inspect does. previous is the verdict Inspect gave the visitor: unless
// it is undecided (every stage passed), a stage decided, an allow too (an
// allow list, a trusted crawler, a stage of the app letting its monitoring
// in), and it is returned as it is, stage never run.
//
// previous must not be nil: a nil one (the verdict Inspect returns with an
// error) is refused with ErrNoPreviousVerdict, stage never run, since
// whether a stage decided is not known.
func (f *Firewall) InspectWith(ctx context.Context, stage inspection.Stage, visitor *inspection.Visitor, previous *inspection.Verdict) (*inspection.Verdict, error) {
	if previous == nil {
		return nil, ErrNoPreviousVerdict
	}
	if !previous.Undecided() {
		return previous, nil
	}
	verdict, err := stage.Inspect(ctx, visitor)
	if err != nil {
		return nil, err
	}
	if verdict == nil {
		verdict = inspection.Undecided()
	}
	return f.settle(ctx, visitor, verdict)
}

func (f *Firewall) settle(ctx context.Context, visitor *inspection.Visitor, verdict *inspection.Verdict) (*inspection.Verdict, error) {
	if verdict.IsAllowed() {
		return verdict, nil
	}
	if f.temporaryBans != nil {
		ban, err := f.temporaryBans.Ban(ctx, visitor, verdict)
		if err != nil {
			return nil, err
		}
		if ban != nil {
			verdict = f.temporaryBans.Announce(verdict, *ban)
			if err := f.dispatch(ctx, &events.IPBanned{Rule: *ban}); err != nil {
				return nil, err
			}
		}
	}
	if f.requestedBans != nil {
		ban, err := f.requestedBans.Ban(ctx, visitor, verdict)
		if err != nil {
			return nil, err
		}
		if ban != nil {
			verdict = f.requestedBans.Announce(verdict, *ban)
			if err := f.dispatch(ctx, &events.IPBanned{Rule: *ban}); err != nil {
				return nil, err
			}
		}
	}
	if f.events == nil {
		return verdict, nil
	}
	now := f.clock.Now()
	if attempts, ok := verdict.ContextValue(inspection.ContextEscalated); ok && verdict.Reason() != "" {
		if n, isInt := attempts.(int); isInt {
			escalated := &events.BanEscalated{Visitor: visitor, Reason: verdict.Reason(), Attempts: n, OccurredAt: now}
			if err := f.events.Dispatch(ctx, escalated); err != nil {
				return nil, err
			}
		}
	}
	if err := f.events.Dispatch(ctx, &events.VisitorBlocked{Visitor: visitor, Verdict: verdict, OccurredAt: now}); err != nil {
		return nil, err
	}
	return verdict, nil
}

// dispatch dispatches event when there is a dispatcher.
func (f *Firewall) dispatch(ctx context.Context, event any) error {
	if f.events == nil {
		return nil
	}
	return f.events.Dispatch(ctx, event)
}
