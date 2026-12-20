package edge_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// PHP EdgeSyncTest: "adds what is missing, removes what should not be
// there, and keeps the rest"
func TestAddsWhatIsMissingRemovesWhatShouldNotBeThereAndKeepsTheRest(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "2.2.2.2", "3.3.3.3")
	fake := newFakeEdge(100)
	fake.seed(t, "2.2.2.2", "7.7.7.7", "10.0.0.0/8")

	result := runOne(t, newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "main", Blocklist: fake}), false)
	if got := sorted(fake.cidrs()); !slices.Equal(got, []string{"1.1.1.1/32", "2.2.2.2/32", "3.3.3.3/32"}) {
		t.Errorf("cidrs = %q", got)
	}
	want := []edgeBatch{
		{Add: []string{}, Remove: []string{"7.7.7.7/32", "10.0.0.0/8"}},
		{Add: []string{"1.1.1.1/32", "3.3.3.3/32"}, Remove: []string{}},
	}
	if !slicesEqualBatches(fake.batches, want) {
		t.Errorf("batches = %+v", fake.batches)
	}
	if !result.Succeeded() || result.Name != "main" || result.Provider != "Fake" || result.Added != 2 || result.Removed != 2 || result.Unchanged != 1 ||
		result.Summary() != "main (Fake): 2 added, 2 removed, 1 unchanged" {
		t.Errorf("result = %+v", result)
	}
	if !slices.Equal(result.Held, []string{"2.2.2.2/32", "1.1.1.1/32", "3.3.3.3/32"}) {
		t.Errorf("held = %q", result.Held)
	}
}

func slicesEqualBatches(got, want []edgeBatch) bool {
	return slices.EqualFunc(got, want, func(a, b edgeBatch) bool {
		return slices.Equal(a.Add, b.Add) && slices.Equal(a.Remove, b.Remove) && slices.Equal(a.Duplicates, b.Duplicates)
	})
}

// PHP EdgeSyncTest: "reports the difference in a dry run and changes
// nothing"
func TestReportsTheDifferenceInADryRunAndChangesNothing(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "2.2.2.2", "10.1.1.1")
	fake := newFakeEdge(100)
	fake.seed(t, "2.2.2.2", "7.7.7.7")

	result := runOne(t, newSync(t, b.desired(nil, 1), edge.Provider{Name: "main", Blocklist: fake}), true)
	if len(fake.batches) != 0 || !slices.Equal(fake.cidrs(), []string{"2.2.2.2/32", "7.7.7.7/32"}) {
		t.Errorf("changed: %+v %q", fake.batches, fake.cidrs())
	}
	if !slices.Equal(cidrList(result.ToAdd), []string{"1.1.1.1/32"}) || !slices.Equal(cidrList(result.ToRemove), []string{"2.2.2.2/32", "7.7.7.7/32"}) ||
		result.Added != 0 || result.OverCap != 2 ||
		result.Summary() != "main (Fake): dry run, would add 1 and remove 2, 0 unchanged; at most 2 over the cap" {
		t.Errorf("result = %+v", result)
	}
}

// PHP EdgeSyncTest: "applies the difference in batches of the provider's
// size"
func TestAppliesTheDifferenceInBatchesOfTheProvidersSize(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4", "1.1.1.5")
	fake := newFakeEdge(2)
	fake.seed(t, "9.9.9.1", "9.9.9.2", "9.9.9.3")

	result := runOne(t, newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "main", Blocklist: fake}), false)
	var sizes []int
	for _, batch := range fake.batches {
		sizes = append(sizes, len(batch.Add)+len(batch.Remove))
	}
	if !slices.Equal(sizes, []int{2, 1, 2, 2, 1}) || result.Added != 5 || result.Removed != 3 {
		t.Errorf("sizes %v, result %+v", sizes, result)
	}
}

// PHP EdgeSyncTest: "removes the items a provider holds twice for one
// entry, in batches, before anything else"
func TestRemovesTheItemsAProviderHoldsTwiceForOneEntryInBatchesBeforeAnythingElse(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "2.2.2.2")
	fake := newFakeEdge(2)
	fake.seed(t, "1.1.1.1", "7.7.7.7")
	fake.duplicates = []string{"dup-1", "dup-2", "dup-3"}
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "main", Blocklist: fake})

	dry := runOne(t, sync, true)
	if dry.Duplicates != 3 || len(fake.batches) != 0 || dry.Summary() != "main (Fake): dry run, would add 1 and remove 1, 1 unchanged; 3 duplicate items" {
		t.Errorf("dry = %+v", dry)
	}

	result := runOne(t, sync, false)
	want := []edgeBatch{
		{Add: []string{}, Remove: []string{}, Duplicates: []string{"dup-1", "dup-2"}},
		{Add: []string{}, Remove: []string{}, Duplicates: []string{"dup-3"}},
		{Add: []string{}, Remove: []string{"7.7.7.7/32"}},
		{Add: []string{"2.2.2.2/32"}, Remove: []string{}},
	}
	if !slicesEqualBatches(fake.batches, want) || result.Removed != 4 || result.Summary() != "main (Fake): 1 added, 4 removed, 1 unchanged; 3 duplicate items" || len(fake.duplicates) != 0 {
		t.Errorf("batches %+v, result %+v", fake.batches, result)
	}
	if got := runOne(t, sync, false).Summary(); got != "main (Fake): 0 added, 0 removed, 2 unchanged" {
		t.Errorf("again: %s", got)
	}
}

// PHP EdgeSyncTest: "treats a batch size below one as one"
func TestTreatsABatchSizeBelowOneAsOne(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "1.1.1.2")
	fake := newFakeEdge(0)
	runOne(t, newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "main", Blocklist: fake}), false)
	if len(fake.batches) != 2 {
		t.Errorf("%d batches", len(fake.batches))
	}
}

// PHP EdgeSyncTest: "stops a provider at the failed batch, counts what was
// applied, and converges on the next run"
func TestStopsAProviderAtTheFailedBatchCountsWhatWasAppliedAndConverges(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "1.1.1.2", "1.1.1.3")
	fake := newFakeEdge(1)
	fake.seed(t, "9.9.9.9")
	fake.failOnApply = 3
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "main", Blocklist: fake})

	first := runOne(t, sync, false)
	if first.Succeeded() || first.Removed != 1 || first.Added != 1 || first.Error != "edge_test.RuntimeException" ||
		first.Summary() != "main (Fake): 1 added, 1 removed, 0 unchanged; failed: edge_test.RuntimeException" ||
		!slices.Equal(first.Held, []string{"1.1.1.1/32"}) {
		t.Errorf("first = %+v", first)
	}
	fake.failOnApply = 0
	second := runOne(t, sync, false)
	if !second.Succeeded() || second.Added != 2 || second.Unchanged != 1 {
		t.Errorf("second = %+v", second)
	}
	if got := sorted(fake.cidrs()); !slices.Equal(got, []string{"1.1.1.1/32", "1.1.1.2/32", "1.1.1.3/32"}) {
		t.Errorf("cidrs = %q", got)
	}
}

// A failed batch of duplicates or of removals stops the provider too.
func TestStopsAtAFailedBatchOfDuplicatesOrRemovals(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1")
	for _, c := range []struct {
		duplicates []string
		want       string
	}{
		{[]string{"dup-1"}, "main (Fake): 0 added, 0 removed, 0 unchanged; 1 duplicate items; failed: edge_test.RuntimeException"},
		{nil, "main (Fake): 0 added, 0 removed, 0 unchanged; failed: edge_test.RuntimeException"},
	} {
		fake := newFakeEdge(10)
		fake.seed(t, "9.9.9.9")
		fake.duplicates = c.duplicates
		fake.failOnApply = 1
		result := runOne(t, newSync(t, b.desired(nil, 10), edge.Provider{Name: "main", Blocklist: fake}), false)
		if result.Summary() != c.want || !slices.Equal(result.Held, []string{"9.9.9.9/32"}) {
			t.Errorf("result = %s, held %q", result.Summary(), result.Held)
		}
	}
}

// PHP EdgeSyncTest: "reports a provider it cannot read, without its
// message, and goes on with the others"
func TestReportsAProviderItCannotReadWithoutItsMessageAndGoesOn(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1")
	broken := newFakeEdge(100)
	broken.failOnRead = &RuntimeException{"read failed at https://secret.example/token"}
	working := newFakeEdge(100)

	results := newSync(t, b.desired(nil, edge.DefaultMaxEntries),
		edge.Provider{Name: "broken", Blocklist: broken}, edge.Provider{Name: "working", Blocklist: working}).Run(context.Background(), false)
	if results[0].Error != "edge_test.RuntimeException" || len(results[0].ToAdd) != 0 || results[0].Held != nil {
		t.Errorf("broken = %+v", results[0])
	}
	if results[1].Added != 1 || !slices.Equal(working.cidrs(), []string{"1.1.1.1/32"}) {
		t.Errorf("working = %+v", results[1])
	}
}

// PHP EdgeSyncTest: "pushes nothing when the bans cannot be read"
func TestPushesNothingWhenTheBansCannotBeRead(t *testing.T) {
	repo := failingRules{RuleRepository: storage.NewInMemoryRuleRepository(nil), bans: &RuntimeException{"SQLSTATE[HY000] [2002] at db.internal"}}
	fake := newFakeEdge(100)
	fake.seed(t, "1.1.1.1")
	result := runOne(t, newSync(t, must(edge.NewDesiredBlocklist(repo, nil, 10)), edge.Provider{Name: "main", Blocklist: fake}), false)
	if result.Error != "edge_test.RuntimeException" || result.Provider != "Fake" || !slices.Equal(fake.cidrs(), []string{"1.1.1.1/32"}) {
		t.Errorf("result = %+v", result)
	}
}

// PHP EdgeSyncTest: "quotes its own failures in full"
func TestQuotesItsOwnFailuresInFull(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1")
	fake := newFakeEdge(100)
	fake.failOnRead = edge.Unreachable("Fake", "network error")
	if got := runOne(t, newSync(t, b.desired(nil, 10), edge.Provider{Name: "main", Blocklist: fake}), false).Error; got != "Fake could not be reached (network error)." {
		t.Errorf("error = %q", got)
	}
}

// PHP EdgeSyncTest: "summarises what was left out"
func TestSummarisesWhatWasLeftOut(t *testing.T) {
	b := newBanStore(t)
	b.deny("1.1.1.1", "10.0.0.1", "8.8.8.8")
	safety, _ := edge.NewSafety([]string{"8.8.8.8"}, nil, nil)
	sync := newSync(t, b.desired(safety, edge.DefaultMaxEntries), edge.Provider{Name: "main", Blocklist: newFakeEdge(100)})
	if got := runOne(t, sync, false).Summary(); got != "main (Fake): 1 added, 0 removed, 0 unchanged; left out: 1 reserved, 1 never_block" || !slices.Equal(sync.Names(), []string{"main"}) {
		t.Errorf("summary = %q, names %q", got, sync.Names())
	}
}

// PHP EdgeSyncTest: "refuses providers without a name" (and, in Go, a
// name given twice or a provider without a driver)
func TestRefusesProvidersWithoutAName(t *testing.T) {
	b := newBanStore(t)
	for _, c := range []struct {
		providers []edge.Provider
		want      string
	}{
		{[]edge.Provider{{Name: "0", Blocklist: newFakeEdge(1)}}, "An edge provider's name must not be empty or a number."},
		{[]edge.Provider{{Name: "-12", Blocklist: newFakeEdge(1)}}, "An edge provider's name must not be empty or a number."},
		{[]edge.Provider{{Name: "", Blocklist: newFakeEdge(1)}}, "An edge provider's name must not be empty or a number."},
		{[]edge.Provider{{Name: "a", Blocklist: newFakeEdge(1)}, {Name: "a", Blocklist: newFakeEdge(1)}}, `An edge provider's name must be unique; "a" is given twice.`},
		{[]edge.Provider{{Name: "a"}}, `The edge provider "a" has no driver.`},
	} {
		_, err := edge.NewSync(b.desired(nil, 1), c.providers)
		if settingKey(t, err) != "" || err.Error() != c.want {
			t.Errorf("err = %v", err)
		}
	}
	for _, name := range []string{"007", "1.5", "+1", "99999999999999999999"} {
		if _, err := edge.NewSync(b.desired(nil, 1), []edge.Provider{{Name: name, Blocklist: newFakeEdge(1)}}); err != nil {
			t.Errorf("%q refused: %v", name, err)
		}
	}
}

// PHP EdgeSyncTest: "has a result that succeeded when there was no error"
func TestHasAResultThatSucceededWhenThereWasNoError(t *testing.T) {
	if !(edge.SyncResult{Name: "a", Provider: "A"}).Succeeded() {
		t.Error("not succeeded")
	}
}

// PHP EdgeSyncTest: "leaves out temporary bans"
func TestLeavesOutTemporaryBans(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.TemporaryDeny("1.1.1.1", enums.ReasonSecondlyLimit, b.clock.Now(), b.clock.Now().Add(time.Hour)))
	fake := newFakeEdge(100)
	runOne(t, newSync(t, b.desired(nil, 10), edge.Provider{Name: "main", Blocklist: fake}), false)
	count, _ := b.rules.Count(context.Background(), enums.RuleTypeTemporaryDeny)
	if len(fake.cidrs()) != 0 || count != 1 {
		t.Errorf("cidrs %q, count %d", fake.cidrs(), count)
	}
}
