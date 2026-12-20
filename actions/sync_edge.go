package actions

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/events"
)

// UnbuiltProvider is an edge provider whose settings could not be built
// (edge.FromSettings reports it).
type UnbuiltProvider struct {
	// Name is the provider's name in the sync ("aws").
	Name string
	// Service is the service ("AWS WAF"); "" stands for Name.
	Service string
	// Error is a safe message (edge.Describe).
	Error string
}

// SyncEdge pushes the permanent bans to the edge firewalls (edge.Sync) and
// keeps what each run did in an edge.StateRepository, for an admin panel
// and health checks (PHP SyncEdge). A dry run changes nothing and records
// nothing. It dispatches events.EdgeSynced.
//
// It never fails for a provider: a provider that failed, or whose settings
// could not be built, has a result with its error. Only a failure of the
// state store or a listener is returned, after every provider has run.
type SyncEdge struct {
	sync    *edge.Sync
	state   edge.StateRepository
	clock   contracts.Clock
	events  contracts.EventDispatcher
	unbuilt []UnbuiltProvider
}

// NewSyncEdge returns the action. events may be nil; unbuilt lists the
// providers whose settings could not be built, reported first.
func NewSyncEdge(sync *edge.Sync, state edge.StateRepository, clock contracts.Clock, events contracts.EventDispatcher, unbuilt []UnbuiltProvider) *SyncEdge {
	return &SyncEdge{sync: sync, state: state, clock: clock, events: events, unbuilt: append([]UnbuiltProvider(nil), unbuilt...)}
}

// Sync runs every provider and returns one result each, the unbuilt ones
// first (a provider of the sync named as an unbuilt one is left out, as
// PHP's keyed results keep the first). The results are returned with a
// store or listener error too.
func (a *SyncEdge) Sync(ctx context.Context, dryRun bool) ([]edge.SyncResult, error) {
	var results []edge.SyncResult
	seen := map[string]bool{}
	for _, u := range a.unbuilt {
		if seen[u.Name] {
			continue
		}
		seen[u.Name] = true
		service := u.Service
		if service == "" {
			service = u.Name
		}
		results = append(results, edge.SyncResult{Name: u.Name, Provider: service, DryRun: dryRun, Error: u.Error})
	}
	for _, result := range a.sync.Run(ctx, dryRun) {
		if !seen[result.Name] {
			seen[result.Name] = true
			results = append(results, result)
		}
	}
	if !dryRun {
		now := a.clock.Now()
		names := make([]string, 0, len(results))
		for _, result := range results {
			if err := a.state.Record(ctx, result, now); err != nil {
				return results, err
			}
			names = append(names, result.Name)
		}
		if err := a.state.KeepOnly(ctx, names); err != nil {
			return results, err
		}
	}
	return results, dispatch(ctx, a.events, &events.EdgeSynced{Results: results, DryRun: dryRun})
}
