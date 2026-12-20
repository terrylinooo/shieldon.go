package actions_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

type keepFixture struct {
	store  *storage.InMemorySettingsRepository
	events *fakes.RecordingDispatcher
	keep   *actions.KeepOffEdge
}

func newKeepFixture() *keepFixture {
	f := &keepFixture{store: storage.NewInMemorySettingsRepository(), events: &fakes.RecordingDispatcher{}}
	f.keep = actions.NewKeepOffEdge(actions.NewUpdateSettings(f.store, settings.DefaultSchema(), actions.UpdateSettingsConfig{
		Static: map[string]any{"edge": map[string]any{"never_block": []string{"192.0.2.10"}}},
		Events: f.events,
	}))
	return f
}

// PHP KeepOffEdgeTest: "adds addresses to never_block, keeping the list in force"
func TestAddsAddressesToNeverBlockKeepingTheListInForce(t *testing.T) {
	f := newKeepFixture()
	list := must(f.keep.Keep(t.Context(), []string{"198.51.100.7", "2001:db8::/48"}))
	want := []string{"192.0.2.10", "198.51.100.7", "2001:db8::/48"}
	if !slices.Equal(list, want) {
		t.Errorf("list = %v", list)
	}
	if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"edge.never_block": []any{"192.0.2.10", "198.51.100.7", "2001:db8::/48"}}) {
		t.Errorf("stored = %#v", got)
	}
	if want := []any{&events.SettingsUpdated{Stored: []string{"edge.never_block"}}}; !reflect.DeepEqual(f.events.Events, want) {
		t.Errorf("events = %#v", f.events.Events)
	}
}

// PHP KeepOffEdgeTest: "stores nothing when every address is listed already"
func TestStoresNothingWhenEveryAddressIsListedAlready(t *testing.T) {
	f := newKeepFixture()
	list := must(f.keep.Keep(t.Context(), []string{"192.0.2.10/32", "::ffff:192.0.2.10"}))
	if !slices.Equal(list, []string{"192.0.2.10"}) || len(stored(t, f.store)) != 0 || len(f.events.Events) != 0 {
		t.Errorf("list %v, stored %v, events %v", list, stored(t, f.store), f.events.Events)
	}
}

// PHP KeepOffEdgeTest: "adds an address given twice once"
func TestAddsAnAddressGivenTwiceOnce(t *testing.T) {
	if list := must(newKeepFixture().keep.Keep(t.Context(), []string{"198.51.100.7", "198.51.100.7/32"})); !slices.Equal(list, []string{"192.0.2.10", "198.51.100.7"}) {
		t.Errorf("list = %v", list)
	}
}

// PHP KeepOffEdgeTest: "refuses what is not an address, storing nothing"
func TestRefusesWhatIsNotAnAddressStoringNothing(t *testing.T) {
	f := newKeepFixture()
	if _, err := f.keep.Keep(t.Context(), []string{"198.51.100.7", "nope"}); !errors.Is(err, actions.ErrInvalidArgument) {
		t.Errorf("err = %v", err)
	}
	if len(stored(t, f.store)) != 0 {
		t.Error("stored")
	}
}

// PHP KeepOffEdgeTest: "refuses to work over a malformed list in force"
func TestRefusesToWorkOverAMalformedListInForce(t *testing.T) {
	keep := actions.NewKeepOffEdge(actions.NewUpdateSettings(storage.NewInMemorySettingsRepository(), settings.DefaultSchema(), actions.UpdateSettingsConfig{
		Static: map[string]any{"edge": map[string]any{"never_block": "nope"}},
	}))
	if _, err := keep.Keep(t.Context(), []string{"198.51.100.7"}); !errors.Is(err, settings.ErrInvalidArgument) {
		t.Errorf("err = %v", err)
	}
}

func TestKeepReturnsTheStoresError(t *testing.T) {
	keep := actions.NewKeepOffEdge(actions.NewUpdateSettings(failingSettings{readOK: true}, settings.DefaultSchema(), actions.UpdateSettingsConfig{}))
	if _, err := keep.Keep(t.Context(), []string{"198.51.100.7"}); err == nil || err.Error() != "store down" {
		t.Errorf("err = %v", err)
	}
}

type syncFixture struct {
	clock  *clock.Frozen
	rules  *storage.InMemoryRuleRepository
	state  *storage.InMemoryEdgeStateRepository
	events *fakes.RecordingDispatcher
	edge   *fakeEdge
}

func newSyncFixture(t *testing.T) *syncFixture {
	f := &syncFixture{clock: clock.NewFrozenAt(1_765_000_000), state: storage.NewInMemoryEdgeStateRepository(), events: &fakes.RecordingDispatcher{}}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	r, err := rules.Deny("1.1.1.7", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	save(t, f.rules, r, err)
	f.edge = newFakeEdge(t, "9.9.9.9")
	return f
}

func (f *syncFixture) sync(providers ...edge.Provider) *edge.Sync {
	return must(edge.NewSync(must(edge.NewDesiredBlocklist(f.rules, nil, edge.DefaultMaxEntries)), providers))
}

// PHP SyncEdgeTest: "syncs, records each run and dispatches EdgeSynced"
func TestSyncsRecordsEachRunAndDispatchesEdgeSynced(t *testing.T) {
	ctx := t.Context()
	f := newSyncFixture(t)
	if err := f.state.Record(ctx, edge.SyncResult{Name: "old", Provider: "Gone", Held: []string{"1.1.1.7/32"}}, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	results := must(actions.NewSyncEdge(f.sync(edge.Provider{Name: "main", Blocklist: f.edge}), f.state, f.clock, f.events, nil).Sync(ctx, false))

	if results[0].Added != 1 || !slices.Equal(results[0].Held, []string{"1.1.1.7/32"}) || !slices.Equal(f.edge.cidrs(), []string{"1.1.1.7/32"}) {
		t.Errorf("result = %+v, edge %v", results[0], f.edge.cidrs())
	}
	syncs := must(f.state.Syncs(ctx))
	if len(syncs) != 1 || syncs[0].Name != "main" || !syncs[0].SyncedAt.Equal(f.clock.Now()) {
		t.Errorf("syncs = %+v", syncs)
	}
	if holders := must(f.state.Holders(ctx, []string{"1.1.1.7/32"})); !reflect.DeepEqual(holders, map[string][]string{"1.1.1.7/32": {"main"}}) {
		t.Errorf("holders = %v", holders)
	}
	if len(f.events.Events) != 1 {
		t.Fatalf("events = %v", f.events.Events)
	}
	synced, ok := f.events.Events[0].(*events.EdgeSynced)
	if !ok || !reflect.DeepEqual(synced.Results, results) || synced.DryRun || !synced.Succeeded() {
		t.Errorf("event = %#v", f.events.Events[0])
	}
}

// PHP SyncEdgeTest: "reports providers whose settings could not be built, and records them"
func TestReportsProvidersWhoseSettingsCouldNotBeBuiltAndRecordsThem(t *testing.T) {
	ctx := t.Context()
	f := newSyncFixture(t)
	results := must(actions.NewSyncEdge(f.sync(edge.Provider{Name: "main", Blocklist: f.edge}), f.state, f.clock, f.events, []actions.UnbuiltProvider{
		{Name: "aws", Service: "AWS WAF", Error: "aws_region is missing."},
		{Name: "odd", Error: "broken"},
		{Name: "odd", Error: "given twice"},
	}).Sync(ctx, false))

	var names []string
	for _, r := range results {
		names = append(names, r.Name)
	}
	if !slices.Equal(names, []string{"aws", "odd", "main"}) || results[0].Provider != "AWS WAF" || results[0].Error != "aws_region is missing." || results[1].Provider != "odd" {
		t.Errorf("results = %+v", results)
	}
	var recorded []string
	for _, r := range must(f.state.Syncs(ctx)) {
		recorded = append(recorded, r.Name)
	}
	if !slices.Equal(recorded, []string{"aws", "main", "odd"}) {
		t.Errorf("recorded = %v", recorded)
	}
	if f.events.Events[0].(*events.EdgeSynced).Succeeded() {
		t.Error("succeeded")
	}
}

// PHP SyncEdgeTest: "changes and records nothing on a dry run"
func TestChangesAndRecordsNothingOnADryRun(t *testing.T) {
	ctx := t.Context()
	f := newSyncFixture(t)
	results := must(actions.NewSyncEdge(f.sync(edge.Provider{Name: "main", Blocklist: f.edge}), f.state, f.clock, nil, nil).Sync(ctx, true))
	if !results[0].DryRun || len(results[0].ToAdd) != 1 || !slices.Equal(results[0].Held, []string{"9.9.9.9/32"}) || !slices.Equal(f.edge.cidrs(), []string{"9.9.9.9/32"}) {
		t.Errorf("result = %+v", results[0])
	}
	if syncs := must(f.state.Syncs(ctx)); len(syncs) != 0 {
		t.Errorf("syncs = %v", syncs)
	}
}

// PHP SyncEdgeTest: "records the entries applied before a failure, and none when the list cannot be read"
func TestRecordsTheEntriesAppliedBeforeAFailureAndNoneWhenTheListCannotBeRead(t *testing.T) {
	ctx := t.Context()
	f := newSyncFixture(t)
	r, err := rules.Deny("1.1.1.8", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	save(t, f.rules, r, err)
	f.edge.failOnApply = 2
	broken := newFakeEdge(t)
	broken.failOnRead = edge.Unreachable("Fake", "")
	results := must(actions.NewSyncEdge(f.sync(edge.Provider{Name: "main", Blocklist: f.edge}, edge.Provider{Name: "down", Blocklist: broken}), f.state, f.clock, nil, nil).Sync(ctx, false))

	if results[0].Succeeded() || results[0].Held == nil || len(results[0].Held) != 0 || results[1].Held != nil {
		t.Errorf("results = %+v", results)
	}
	syncs := must(f.state.Syncs(ctx))
	if syncs[0].Name != "down" || syncs[0].Held != nil || syncs[1].Held == nil || *syncs[1].Held != 0 {
		t.Errorf("syncs = %+v", syncs)
	}
}

// failingState is an edge state store whose writes fail.
type failingState struct {
	edge.StateRepository
	recordOK bool
}

func (f failingState) Record(context.Context, edge.SyncResult, time.Time) error {
	if f.recordOK {
		return nil
	}
	return errors.New("record failed")
}

func (failingState) KeepOnly(context.Context, []string) error { return errors.New("keep failed") }

func TestSyncReturnsTheStateStoresErrorWithTheResults(t *testing.T) {
	f := newSyncFixture(t)
	for want, state := range map[string]failingState{"record failed": {}, "keep failed": {recordOK: true}} {
		results, err := actions.NewSyncEdge(f.sync(edge.Provider{Name: "main", Blocklist: f.edge}), state, f.clock, nil, nil).Sync(t.Context(), false)
		if err == nil || err.Error() != want || len(results) != 1 {
			t.Errorf("%s: %v, %v", want, results, err)
		}
	}
}
