package storetest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/edge"
)

// EdgeStateRepository runs the EdgeStateRepository contract (PHP
// edgeStateRepositoryContract).
func EdgeStateRepository(t *testing.T, newRepo func(t *testing.T) edge.StateRepository) {
	noHolders := map[string][]string{}
	noSyncs := []edge.SyncRecord{}
	none := []edge.ExclusionCount{}
	held := func(n int) *int { return &n }
	record := func(t *testing.T, r edge.StateRepository, result edge.SyncResult, offset int64) {
		ok(t, r.Record(t.Context(), result, at(offset)))
	}

	t.Run("starts empty", func(t *testing.T) {
		r := newRepo(t)
		want(t, "syncs", noSyncs)(r.Syncs(t.Context()))
		want(t, "holders", noHolders)(r.Holders(t.Context(), []string{"192.0.2.1/32"}))
	})

	t.Run("keeps the last run of each provider, by name", func(t *testing.T) {
		r := newRepo(t)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Added: 9, Held: []string{}}, 0)
		record(t, r, edge.SyncResult{
			Name: "cloudflare", Provider: "Cloudflare", Added: 2, Removed: 1, Unchanged: 40,
			Excluded: []edge.ExclusionCount{{Why: "reserved", Count: 1}, {Why: "allowed", Count: 2}},
			OverCap:  3, Duplicates: 4, Held: []string{"198.51.100.7/32", "2001:db8::/48"},
		}, 60)
		record(t, r, edge.SyncResult{Name: "aws", Provider: "AWS WAF", Error: "AWS WAF could not be reached."}, 0)
		want(t, "syncs", []edge.SyncRecord{
			{Name: "aws", Provider: "AWS WAF", SyncedAt: at(0), Excluded: none, Error: "AWS WAF could not be reached."},
			{Name: "cloudflare", Provider: "Cloudflare", SyncedAt: at(60), Added: 2, Removed: 1, Unchanged: 40, Duplicates: 4,
				Excluded: []edge.ExclusionCount{{Why: "allowed", Count: 2}, {Why: "reserved", Count: 1}}, OverCap: 3, Held: held(2)},
		})(r.Syncs(t.Context()))
	})

	t.Run("does not record a dry run", func(t *testing.T) {
		r := newRepo(t)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", DryRun: true, Held: []string{"198.51.100.7/32"}}, 1-Start)
		want(t, "syncs", noSyncs)(r.Syncs(t.Context()))
		want(t, "holders", noHolders)(r.Holders(t.Context(), []string{"198.51.100.7/32"}))
	})

	t.Run("tells which providers hold each entry", func(t *testing.T) {
		r := newRepo(t)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: []string{"198.51.100.7/32", "203.0.113.0/24"}}, 0)
		record(t, r, edge.SyncResult{Name: "aws", Provider: "AWS WAF", Held: []string{"198.51.100.7/32"}}, 0)
		want(t, "holders", map[string][]string{
			"198.51.100.7/32": {"aws", "cloudflare"},
			"203.0.113.0/24":  {"cloudflare"},
		})(r.Holders(t.Context(), []string{"203.0.113.0/24", "198.51.100.7/32", "192.0.2.1/32", "198.51.100.7/32"}))
		want(t, "holders of none", noHolders)(r.Holders(t.Context(), []string{}))
	})

	t.Run("replaces the entries a provider holds with those of its last run", func(t *testing.T) {
		r := newRepo(t)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: []string{"198.51.100.7/32", "198.51.100.8/32"}}, 0)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: []string{"198.51.100.8/32", "198.51.100.9/32"}}, 0)
		want(t, "holders", map[string][]string{
			"198.51.100.8/32": {"cloudflare"},
			"198.51.100.9/32": {"cloudflare"},
		})(r.Holders(t.Context(), []string{"198.51.100.7/32", "198.51.100.8/32", "198.51.100.9/32"}))
	})

	t.Run("keeps the entries known before when a run could not read the list", func(t *testing.T) {
		r := newRepo(t)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: []string{"198.51.100.7/32"}}, 0)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Error: "down"}, 0)
		want(t, "holders", map[string][]string{"198.51.100.7/32": {"cloudflare"}})(r.Holders(t.Context(), []string{"198.51.100.7/32"}))
		syncs := must[[]edge.SyncRecord](t)(r.Syncs(t.Context()))
		eq(t, "held", syncs[0].Held, (*int)(nil))
		eq(t, "succeeded", syncs[0].Succeeded(), false)
	})

	t.Run("holds more entries than one statement takes", func(t *testing.T) {
		r := newRepo(t)
		all := make([]string, 1200)
		for i := range all {
			all[i] = fmt.Sprintf("198.51.%d.%d/32", i/250, i%250)
		}
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: all}, 1-Start)
		eq(t, "holders", len(must[map[string][]string](t)(r.Holders(t.Context(), all))), 1200)
		eq(t, "held", must[[]edge.SyncRecord](t)(r.Syncs(t.Context()))[0].Held, held(1200))
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: all[600:]}, 2-Start)
		eq(t, "holders after", len(must[map[string][]string](t)(r.Holders(t.Context(), all))), 600)
	})

	t.Run("pages through the entries a provider holds, with a search", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: []string{"198.51.100.9/32", "198.51.100.7/32", "198.51.100.8/32", "2001:db8::/48"}}, 0)
		record(t, r, edge.SyncResult{Name: "aws", Provider: "AWS WAF", Held: []string{"198.51.100.7/32"}}, 0)
		want(t, "all", []string{"198.51.100.7/32", "198.51.100.8/32", "198.51.100.9/32", "2001:db8::/48"})(r.Entries(ctx, "cloudflare", "", 100, 0))
		want(t, "count", 4)(r.CountEntries(ctx, "cloudflare", ""))
		want(t, "page", []string{"198.51.100.8/32", "198.51.100.9/32"})(r.Entries(ctx, "cloudflare", "", 2, 1))
		want(t, "search", []string{"198.51.100.7/32", "198.51.100.8/32"})(r.Entries(ctx, "cloudflare", " 198.51 ", 2, 0))
		want(t, "count search", 3)(r.CountEntries(ctx, "cloudflare", "198.51"))
		want(t, "upper case", []string{"2001:db8::/48"})(r.Entries(ctx, "cloudflare", "2001:DB8", 100, 0))
		want(t, "whole address", []string{"2001:db8::/48"})(r.Entries(ctx, "cloudflare", " 2001:0DB8:0:0:: ", 100, 0))
		want(t, "wildcard", []string{})(r.Entries(ctx, "cloudflare", "%", 100, 0))
		want(t, "count wildcard", 0)(r.CountEntries(ctx, "cloudflare", "_"))
		want(t, "aws", []string{"198.51.100.7/32"})(r.Entries(ctx, "aws", "", 100, 0))
		want(t, "unknown", []string{})(r.Entries(ctx, "google", "", 100, 0))
		want(t, "count unknown", 0)(r.CountEntries(ctx, "google", ""))
		want(t, "negative page", []string{})(r.Entries(ctx, "cloudflare", "", -1, -5))
		want(t, "past the end", []string{})(r.Entries(ctx, "cloudflare", "", 10, 10))
	})

	t.Run("forgets the providers no longer configured", func(t *testing.T) {
		r := newRepo(t)
		record(t, r, edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: []string{"198.51.100.7/32"}}, 0)
		record(t, r, edge.SyncResult{Name: "aws", Provider: "AWS WAF", Held: []string{"198.51.100.7/32"}}, 0)
		ok(t, r.KeepOnly(t.Context(), []string{"aws", "google", "aws"}))
		names := []string{}
		for _, s := range must[[]edge.SyncRecord](t)(r.Syncs(t.Context())) {
			names = append(names, s.Name)
		}
		eq(t, "names", names, []string{"aws"})
		want(t, "holders", map[string][]string{"198.51.100.7/32": {"aws"}})(r.Holders(t.Context(), []string{"198.51.100.7/32"}))
		ok(t, r.KeepOnly(t.Context(), nil))
		want(t, "syncs", noSyncs)(r.Syncs(t.Context()))
		want(t, "holders", noHolders)(r.Holders(t.Context(), []string{"198.51.100.7/32"}))
	})

	t.Run("refuses a name it cannot keep", func(t *testing.T) {
		r := newRepo(t)
		for _, name := range []string{"", strings.Repeat("n", 65)} {
			fails(t, "record", r.Record(t.Context(), edge.SyncResult{Name: name, Provider: "Cloudflare"}, at(1-Start)), edge.ErrInvalidArgument)
		}
	})
}
