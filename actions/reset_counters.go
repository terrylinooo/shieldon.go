package actions

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// ResetCounters is an administrator starting the filter counts of an IP
// address over, as a solved challenge does (ResolveChallenge): every
// inspection.Resettable stage forgets what it counted for the address's
// client (the address, or its IPv6 network) in its current windows (PHP
// ResetCounters).
//
// Stored rules are not touched; UnbanIP lifts a ban. It dispatches
// events.CountersReset.
type ResetCounters struct {
	pipeline *inspection.InspectionPipeline
	events   contracts.EventDispatcher
}

// NewResetCounters returns the action. events may be nil.
func NewResetCounters(pipeline *inspection.InspectionPipeline, events contracts.EventDispatcher) *ResetCounters {
	return &ResetCounters{pipeline: pipeline, events: events}
}

// Reset starts the counts of ip over. It returns an error wrapping
// ErrInvalidArgument when the IP is not valid.
func (a *ResetCounters) Reset(ctx context.Context, ip string) error {
	visitor, err := inspection.NewVisitor(inspection.VisitorParams{IP: ip})
	if err != nil {
		return refused(err)
	}
	if err := a.pipeline.Reset(ctx, visitor); err != nil {
		return err
	}
	return dispatch(ctx, a.events, &events.CountersReset{IP: visitor.IP()})
}
