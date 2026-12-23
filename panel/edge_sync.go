package panel

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
)

// DefaultEdgeSyncDelay is how long EdgeSyncOnChange waits after a change
// before it syncs, so the bans that come meanwhile go in the same run
// (the PHP package's shieldon.edge.delay).
const DefaultEdgeSyncDelay = 10 * time.Second

// SyncEdge pushes the permanent bans to the edge firewalls switched on
// (edge.drivers), as the settings in force set them up (PHP's
// SyncEdgeFirewall job): the drivers built from their settings, the
// credentials stored here opened (Firewall.SettingsSecrets), the cap
// (edge.max_entries), edge.dry_run, and the exclusions the Edge firewalls
// page shows (edge.never_block, the allow list and, while
// edge.skip_trusted_bots is on, the crawlers the trusted crawlers stage
// verified: Firewall.TrustedBots). What each provider did is recorded in
// Firewall.EdgeState, which the panel's pages read, and
// events.EdgeSynced is dispatched to events (nil for none).
//
// Run it from the app's scheduled job, one run at a time; EdgeSyncOnChange
// runs it soon after a ban too. A provider whose settings cannot be built
// has a result with its error. It returns nothing when no edge firewall
// is switched on, and the error of the settings, of a malformed
// exclusion list, of the state store or of a listener.
func (p *Panel) SyncEdge(ctx context.Context, events contracts.EventDispatcher) ([]edge.SyncResult, error) {
	f := &p.firewall
	s, err := f.settings(ctx)
	if err != nil {
		return nil, err
	}
	e := f.edge(ctx, s)
	if len(e.names) == 0 {
		return nil, nil
	}
	safety, err := e.safety()
	if err != nil {
		return nil, err
	}
	limit, _ := s.Int("edge.max_entries", edge.DefaultMaxEntries)
	// The schema keeps edge.max_entries at 1 or more.
	desired, _ := edge.NewDesiredBlocklist(f.Rules, safety, limit)
	var providers []edge.Provider
	var unbuilt []actions.UnbuiltProvider
	for _, name := range e.names {
		if driver, ok := e.built[name]; ok {
			providers = append(providers, edge.Provider{Name: name, Blocklist: driver})
			continue
		}
		unbuilt = append(unbuilt, actions.UnbuiltProvider{Name: name, Service: providerOf(name), Error: e.problems[name]})
	}
	// The names are edge.drivers', each once and none a number.
	sync, _ := edge.NewSync(desired, providers)
	dryRun, _ := s.Bool("edge.dry_run", false)
	return actions.NewSyncEdge(sync, f.EdgeState, p.clock, events, unbuilt).Sync(ctx, dryRun)
}

// EdgeSyncOnChange runs SyncEdge soon after what the edge should block may
// have changed, while edge.sync_on_change is on and an edge firewall is
// switched on (PHP QueueEdgeSync): a permanent ban stored, escalated or
// lifted, an address allowed (it may have been banned), the allow list or
// an edge setting changed, expired rules deleted. Temporary bans, and the
// bans a stage asks for with an expiry, are never pushed, so they start
// nothing.
//
// Register Handle with the dispatcher the app gives the firewall and the
// actions (dispatch.On(onChange.Handle)): without it, edge.sync_on_change
// has no effect and only the app's scheduled SyncEdge pushes the bans. One
// sync waits at a time, Delay after the change that started it, so the
// changes that come meanwhile go in the same run; runs never overlap. It
// runs in the background and never fails the request that made the
// change: a failure is logged (Options.Logger), and the scheduled sync
// catches up. Each process syncs on its own changes.
type EdgeSyncOnChange struct {
	// Events hears each sync's events.EdgeSynced: the app's dispatcher,
	// set before the first change. nil: none.
	Events contracts.EventDispatcher

	p       *Panel
	delay   time.Duration
	mu      sync.Mutex
	pending bool
	running sync.Mutex
	runs    sync.WaitGroup
}

// EdgeSyncOnChange returns the listener that syncs delay after a change
// (0 or less: DefaultEdgeSyncDelay).
func (p *Panel) EdgeSyncOnChange(delay time.Duration) *EdgeSyncOnChange {
	if delay <= 0 {
		delay = DefaultEdgeSyncDelay
	}
	return &EdgeSyncOnChange{p: p, delay: delay}
}

// Handle hears an event, any of the module's (dispatch.On takes it for
// every type), and starts a sync for one that changes what the edge
// should block. It never returns an error.
func (l *EdgeSyncOnChange) Handle(ctx context.Context, event any) error {
	if !changesEdge(event) {
		return nil
	}
	s, err := l.p.firewall.settings(ctx)
	if err != nil {
		l.p.logger.Error("shieldon: the edge sync after a change was not started: the settings cannot be read", "error", err)
		return nil
	}
	if on, _ := s.Bool("edge.sync_on_change", true); !on || len(edgeNames(s)) == 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pending {
		return nil
	}
	l.pending = true
	l.runs.Add(1)
	time.AfterFunc(l.delay, l.run)
	return nil
}

func (l *EdgeSyncOnChange) run() {
	defer l.runs.Done()
	l.running.Lock()
	defer l.running.Unlock()
	l.mu.Lock()
	l.pending = false
	l.mu.Unlock()
	if _, err := l.p.SyncEdge(context.Background(), l.Events); err != nil {
		l.p.logger.Error("shieldon: the edge sync after a change failed; the scheduled sync catches up", "error", err)
	}
}

// Wait waits for the syncs started so far: at shutdown, so none is cut
// short.
func (l *EdgeSyncOnChange) Wait() { l.runs.Wait() }

// changesEdge reports whether event may change what the edge should
// block.
func changesEdge(event any) bool {
	switch e := event.(type) {
	case *events.IPBanned:
		return edge.Pushes(e.Rule)
	case *events.IPUnbanned:
		return e.Rule.Type() == enums.RuleTypeDeny
	case *events.IPAllowed, *events.BanEscalated:
		return true
	case *events.ExpiredPruned:
		return e.Rules > 0
	case *events.SettingsUpdated:
		for _, key := range append(append([]string(nil), e.Stored...), e.Forgotten...) {
			if key == "rules.ip.allow" || strings.HasPrefix(key, "edge.") {
				return true
			}
		}
	}
	return false
}
