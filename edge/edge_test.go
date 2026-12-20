package edge_test

import (
	"errors"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/rules"
)

func mustEntry(t *testing.T, text string) edge.Entry {
	t.Helper()
	e, err := edge.NewEntry(text, "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestKeepsAnEntryInCanonicalCIDRFormWithItsFamily(t *testing.T) {
	v4 := mustEntry(t, "8.8.8.8")
	v6 := mustEntry(t, "2606:4700:0000::0001/64")
	if v4.CIDR() != "8.8.8.8/32" || v4.Family() != enums.IPFamilyV4 || !v4.IsSingleAddress() || v4.Notation() != "8.8.8.8" {
		t.Errorf("v4: %q %q %v %q", v4.CIDR(), v4.Family(), v4.IsSingleAddress(), v4.Notation())
	}
	if v6.CIDR() != "2606:4700::/64" || v6.Family() != enums.IPFamilyV6 || v6.Notation() != "2606:4700::/64" || v6.Range().Prefix() != 64 {
		t.Errorf("v6: %q %q %q %d", v6.CIDR(), v6.Family(), v6.Notation(), v6.Range().Prefix())
	}
	if got := mustEntry(t, "::ffff:8.8.4.4").CIDR(); got != "8.8.4.4/32" {
		t.Errorf("mapped: %q", got)
	}
}

func TestRefusesAnEntryThatIsNotAnAddressOrRange(t *testing.T) {
	if _, err := edge.NewEntry("8.8.8.300", "", time.Time{}); !errors.Is(err, ipnet.ErrInvalidRange) {
		t.Errorf("err = %v", err)
	}
}

func TestBuildsAnEntryFromAStoredBanToTheSecond(t *testing.T) {
	since := time.Date(2026, 12, 1, 8, 0, 0, 750_000_000, time.UTC)
	rule, err := rules.Deny("1.1.1.1", enums.ReasonManualBan, since, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	entry := edge.EntryFromRule(rule)
	if entry.CIDR() != "1.1.1.1/32" || entry.Reason() != enums.ReasonManualBan || entry.Since().Format("2006-01-02 15:04:05.000000") != "2026-12-01 08:00:00.000000" {
		t.Errorf("entry: %q %q %v", entry.CIDR(), entry.Reason(), entry.Since())
	}
	if !mustEntry(t, "1.1.1.1").Since().IsZero() {
		t.Error("an entry without a ban has a since")
	}
}

func TestSummarizesARun(t *testing.T) {
	a, b := mustEntry(t, "192.0.2.1"), mustEntry(t, "192.0.2.2")
	cases := []struct {
		result edge.SyncResult
		want   string
	}{
		{edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Added: 2, Removed: 1, Unchanged: 40},
			"cloudflare (Cloudflare): 2 added, 1 removed, 40 unchanged"},
		{edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", DryRun: true, ToAdd: []edge.Entry{a, b}, ToRemove: []edge.Entry{a}, Unchanged: 3},
			"cloudflare (Cloudflare): dry run, would add 2 and remove 1, 3 unchanged"},
		{edge.SyncResult{
			Name: "cloudflare", Provider: "Cloudflare", Added: 2, Removed: 1, Unchanged: 40, Duplicates: 2,
			Excluded: []edge.ExclusionCount{{Why: "reserved", Count: 1}, {Why: "allowed", Count: 2}}, OverCap: 3, Error: "Cloudflare could not be reached.",
		}, "cloudflare (Cloudflare): 2 added, 1 removed, 40 unchanged; 2 duplicate items; left out: 1 reserved, 2 allowed; at most 3 over the cap; failed: Cloudflare could not be reached."},
	}
	for _, c := range cases {
		if got := c.result.Summary(); got != c.want {
			t.Errorf("Summary() = %q, want %q", got, c.want)
		}
	}
	if !cases[0].result.Succeeded() || cases[2].result.Succeeded() {
		t.Error("Succeeded is wrong")
	}
}

func TestBuildsARecordFromAResultToTheSecond(t *testing.T) {
	record := edge.SyncRecordFromResult(
		edge.SyncResult{Name: "main", Provider: "Fake", Added: 1, Held: []string{"1.1.1.1/32"}},
		time.Unix(1_700_000_000, 750_000_000),
	)
	if !record.SyncedAt.Equal(clock.At(1_700_000_000)) || record.SyncedAt.Nanosecond() != 0 || record.Held == nil || *record.Held != 1 || !record.Succeeded() {
		t.Errorf("record = %+v", record)
	}
	failed := edge.SyncRecordFromResult(edge.SyncResult{Name: "main", Error: "down"}, clock.At(1))
	if failed.Held != nil || failed.Succeeded() {
		t.Errorf("failed = %+v", failed)
	}
}
