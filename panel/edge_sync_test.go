package panel

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// verifiedBots stands for the trusted crawlers stage, which verified
// verified.
type verifiedBots struct{ verified []string }

func (verifiedBots) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

func (v verifiedBots) IsVerified(_ context.Context, ip string) (bool, error) {
	return slices.Contains(v.verified, ip), nil
}

// trustedStage gives the seed's catalog a trusted crawlers stage built by
// build, as the firewall runs it.
func trustedStage(t *testing.T, build pipeline.Factory) func(*Options) {
	return func(o *Options) {
		t.Helper()
		catalog, err := pipeline.NewCatalog(pipeline.Config{
			Stages: seedSpecs(), Components: o.Firewall.Catalog.Components(), Settings: o.Firewall.Catalog.Loader(),
			Rules: o.Firewall.Rules, Counters: o.Counters, Clock: o.Clock,
			Overrides: map[string]pipeline.Factory{pipeline.IDTrustedBots: build},
		})
		if err != nil {
			t.Fatal(err)
		}
		o.Firewall.Catalog = catalog
	}
}

func verifying(t *testing.T, ips ...string) func(*Options) {
	return trustedStage(t, func(context.Context, pipeline.Build) (inspection.Stage, error) { return verifiedBots{ips}, nil })
}

// excludedFor returns the reasons the blocklist view gives for the bans it
// keeps off the edge, by address.
func excludedFor(t *testing.T, rp *replay) map[string]string {
	t.Helper()
	body := answer(t, rp.call(http.MethodGet, "/api/edge/blocklist/cloudflare?view=excluded", nil), http.StatusOK)
	reasons := map[string]string{}
	for _, item := range body["data"].([]any) {
		item := item.(map[string]any)
		reasons[item["address"].(string)] = orText(item["reason"])
	}
	return reasons
}

// dryRun syncs the panel's edge firewalls in a dry run and returns what
// it kept off each, by reason.
func dryRun(t *testing.T, rp *replay) map[string]int {
	t.Helper()
	ctx := context.Background()
	if err := rp.f.panel.firewall.Settings.Put(ctx, map[string]any{"edge.dry_run": true}); err != nil {
		t.Fatal(err)
	}
	results, err := rp.f.panel.SyncEdge(ctx, nil)
	if err != nil || len(results) != 1 || results[0].Name != "cloudflare" || !results[0].DryRun || results[0].Error != "" {
		t.Fatalf("%+v %v", results, err)
	}
	excluded := map[string]int{}
	for _, e := range results[0].Excluded {
		excluded[e.Why] = e.Count
	}
	return excluded
}

// The crawlers the firewall's trusted crawlers stage verified are kept off
// the edge, by the Edge firewalls page and the sync alike, while
// edge.skip_trusted_bots is on and the stage is switched on.
func TestTheVerifiedCrawlersAreKeptOffTheEdge(t *testing.T) {
	const crawler = "1.0.0.50"
	t.Run("the stage the firewall runs", func(t *testing.T) {
		rp := on(t, "ada", nil, verifying(t, crawler))
		if got := excludedFor(t, rp); got[crawler] != string(enums.EdgeExclusionTrustedBot) {
			t.Fatalf("%v", got)
		}
		if got := dryRun(t, rp); got[string(enums.EdgeExclusionTrustedBot)] != 1 {
			t.Fatalf("%v", got)
		}
	})
	t.Run("edge.skip_trusted_bots off", func(t *testing.T) {
		rp := on(t, "ada", putSettings(t, map[string]any{"edge.skip_trusted_bots": false}), verifying(t, crawler))
		if got := excludedFor(t, rp); got[crawler] != "" {
			t.Fatalf("%v", got)
		}
		if got := dryRun(t, rp); got[string(enums.EdgeExclusionTrustedBot)] != 0 {
			t.Fatalf("%v", got)
		}
	})
	t.Run("the stage switched off", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) {
			disabled, _ := f.Settings.All(context.Background())
			off := append(slices.Clone(anyStrings(disabled[pipeline.SettingDisabled])), pipeline.IDTrustedBots)
			putSettings(t, map[string]any{pipeline.SettingDisabled: off})(f)
		}, verifying(t, crawler))
		if got := excludedFor(t, rp); got[crawler] != "" {
			t.Fatalf("%v", got)
		}
	})
	t.Run("the app's own", func(t *testing.T) {
		rp := on(t, "ada", nil, verifying(t, crawler), func(o *Options) {
			o.Firewall.TrustedBots = func(context.Context, string) (bool, error) { return false, nil }
		})
		if got := excludedFor(t, rp); got[crawler] != "" {
			t.Fatalf("%v", got)
		}
	})
	t.Run("the stages cannot be built", func(t *testing.T) {
		rp := on(t, "ada", nil, trustedStage(t, func(context.Context, pipeline.Build) (inspection.Stage, error) { return nil, errBroken }))
		rp.expect(rp.call(http.MethodGet, "/api/edge/blocklist/cloudflare?view=excluded", nil), http.StatusInternalServerError)
	})
}

func anyStrings(v any) []string {
	var out []string
	switch list := v.(type) {
	case []string:
		out = list
	case []any:
		for _, s := range list {
			out = append(out, s.(string))
		}
	}
	return out
}

func TestTheEdgeSync(t *testing.T) {
	ctx := context.Background()
	t.Run("pushes the bans and records what it did", func(t *testing.T) {
		rp := on(t, "ada", nil)
		results, err := rp.f.panel.SyncEdge(ctx, nil)
		// The fake answers only the list's reading: the change fails, and
		// is recorded.
		if err != nil || len(results) != 1 || results[0].DryRun || results[0].Error == "" || len(results[0].ToRemove) != 1 {
			t.Fatalf("%+v %v", results, err)
		}
		syncs, _ := rp.f.panel.firewall.EdgeState.Syncs(ctx)
		if len(syncs) != 1 || syncs[0].Error == "" {
			t.Fatalf("%+v", syncs)
		}
	})
	t.Run("an edge firewall not set up", func(t *testing.T) {
		rp := on(t, "ada", putSettings(t, map[string]any{"edge.drivers": []string{"cloudflare", "aws"}, "edge.dry_run": true}))
		results, err := rp.f.panel.SyncEdge(ctx, nil)
		if err != nil || len(results) != 2 || results[0].Name != "aws" || results[0].Provider != "AWS WAF" || !strings.Contains(results[0].Error, "aws_access_key_id") {
			t.Fatalf("%+v %v", results, err)
		}
	})
	t.Run("none switched on", func(t *testing.T) {
		rp := on(t, "ada", putSettings(t, map[string]any{"edge.drivers": []string{}}))
		if results, err := rp.f.panel.SyncEdge(ctx, nil); err != nil || results != nil {
			t.Fatalf("%+v %v", results, err)
		}
	})
	t.Run("the settings unreadable", func(t *testing.T) {
		rp := on(t, "ada", breakSettings)
		if _, err := rp.f.panel.SyncEdge(ctx, nil); !errors.Is(err, errBroken) {
			t.Fatal(err)
		}
	})
	t.Run("a malformed exclusion", func(t *testing.T) {
		names, _ := settings.NewSetting("edge.never_block", enums.SettingTypeNames, settings.Bounds{})
		defaults := DefaultSettings()
		defaults["edge.never_block"] = []string{"not an address"}
		rp := on(t, "ada", nil, func(o *Options) {
			o.Firewall.Schema = settings.DefaultSchema().With(names)
			o.Firewall.Defaults = defaults
			withCatalog(t, o, seedSpecs(), o.Firewall.Catalog.Components())
		})
		if err := rp.f.panel.firewall.Settings.Forget(ctx, "edge.never_block"); err != nil {
			t.Fatal(err)
		}
		if _, err := rp.f.panel.SyncEdge(ctx, nil); err == nil || !strings.Contains(err.Error(), "never_block") {
			t.Fatal(err)
		}
	})
}

// recorder keeps the events it hears.
type recorder struct {
	mu   sync.Mutex
	seen []any
}

func (r *recorder) Dispatch(_ context.Context, event any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, event)
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

func TestTheEdgeSyncOnChange(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1_765_000_000, 0)
	permanent, _ := rules.Deny("198.18.0.1", enums.ReasonManualBan, now, time.Time{})
	temporary, _ := rules.TemporaryDeny("198.18.0.2", enums.ReasonMinutelyLimit, now, now.Add(time.Hour))
	allowed, _ := rules.Allow("198.18.0.3", now, time.Time{})
	t.Run("hears what changes the edge", func(t *testing.T) {
		for _, c := range []struct {
			event any
			want  bool
		}{
			{&events.IPBanned{Rule: permanent}, true},
			{&events.IPBanned{Rule: temporary}, false},
			{&events.IPUnbanned{Rule: permanent}, true},
			{&events.IPUnbanned{Rule: temporary}, false},
			{&events.IPAllowed{Rule: allowed}, true},
			{&events.BanEscalated{}, true},
			{&events.ExpiredPruned{Rules: 1}, true},
			{&events.ExpiredPruned{Logs: 3}, false},
			{&events.SettingsUpdated{Stored: []string{"captcha.driver"}, Forgotten: []string{"rules.ip.allow"}}, true},
			{&events.SettingsUpdated{Stored: []string{"edge.max_entries"}}, true},
			{&events.SettingsUpdated{Stored: []string{"captcha.driver"}}, false},
			{&events.EdgeSynced{}, false},
		} {
			if got := changesEdge(c.event); got != c.want {
				t.Errorf("%T %+v: %v", c.event, c.event, got)
			}
		}
	})
	t.Run("one sync for the changes that come before it runs", func(t *testing.T) {
		rp := on(t, "ada", putSettings(t, map[string]any{"edge.dry_run": true}))
		onChange := rp.f.panel.EdgeSyncOnChange(20 * time.Millisecond)
		heard := &recorder{}
		onChange.Events = heard
		for range 3 {
			if err := onChange.Handle(ctx, &events.IPBanned{Rule: permanent}); err != nil {
				t.Fatal(err)
			}
		}
		onChange.Wait()
		if heard.count() != 1 {
			t.Fatalf("%d syncs", heard.count())
		}
		// The next change starts another.
		_ = onChange.Handle(ctx, &events.IPBanned{Rule: permanent})
		onChange.Wait()
		if heard.count() != 2 {
			t.Fatalf("%d syncs", heard.count())
		}
	})
	t.Run("nothing to sync", func(t *testing.T) {
		for name, values := range map[string]map[string]any{
			"edge.sync_on_change off": {"edge.sync_on_change": false},
			"no edge firewall":        {"edge.drivers": []string{}},
		} {
			rp := on(t, "ada", putSettings(t, values))
			onChange := rp.f.panel.EdgeSyncOnChange(0)
			_ = onChange.Handle(ctx, &events.IPBanned{Rule: permanent})
			_ = onChange.Handle(ctx, &events.IPBanned{Rule: temporary})
			if onChange.delay != DefaultEdgeSyncDelay || onChange.pending {
				t.Errorf("%s: %v", name, onChange.pending)
			}
		}
	})
	t.Run("the settings unreadable", func(t *testing.T) {
		rp := on(t, "ada", breakSettings)
		onChange := rp.f.panel.EdgeSyncOnChange(time.Millisecond)
		if err := onChange.Handle(ctx, &events.IPBanned{Rule: permanent}); err != nil || onChange.pending {
			t.Fatal(err)
		}
		if !strings.Contains(rp.f.logs.String(), "was not started") {
			t.Fatal(rp.f.logs.String())
		}
	})
	t.Run("a sync that fails is logged", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) { f.EdgeState = unrecorded{f.EdgeState} })
		onChange := rp.f.panel.EdgeSyncOnChange(time.Millisecond)
		_ = onChange.Handle(ctx, &events.IPBanned{Rule: permanent})
		onChange.Wait()
		if !strings.Contains(rp.f.logs.String(), "the scheduled sync catches up") {
			t.Fatal(rp.f.logs.String())
		}
	})
}

// A visitor factory behind an edge gives the panel its trusted edge and
// the ranges it trusts; a trusted edge it does not read behind is
// refused.
func TestTheTrustedEdgeComesFromTheVisitorFactory(t *testing.T) {
	ranges := httpx.ProxyRanges{Ranges: []string{"173.245.48.0/20"}, Updated: "2026-12-01", Source: "test"}
	cloudflare, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, &ranges, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})
	t.Run("the factory's edge and ranges", func(t *testing.T) {
		rp := on(t, "ada", nil, func(o *Options) { o.Visitors = cloudflare })
		body := answer(t, rp.call(http.MethodGet, "/api/edge/ranges", nil), http.StatusOK)
		if body["preset"] != "cloudflare" {
			t.Fatalf("%v", body)
		}
		page := answer(t, rp.call(http.MethodGet, "/api/edge/ranges/cloudflare", nil), http.StatusOK)
		if w(page) == "" || len(page["data"].([]any)) != 1 || page["data"].([]any)[0] != "173.245.48.0/20" {
			t.Fatalf("%v", page)
		}
		aws := answer(t, rp.call(http.MethodGet, "/api/edge/ranges/aws", nil), http.StatusOK)
		if len(aws["data"].([]any)) < 2 {
			t.Fatalf("%v", aws)
		}
		if got := system(t, rp, false); !got.has("Trusted proxy ranges", enums.HealthStatusOK, "those the visitor factory trusts") {
			t.Fatalf("%+v", got.Health)
		}
	})
	t.Run("ranges the factory has not read", func(t *testing.T) {
		rp := on(t, "ada", nil, func(o *Options) {
			o.Visitors, o.Firewall.TrustedEdge = cloudflare, enums.TrustedEdgeCloudflare
			o.Firewall.EdgeRanges = func(_ context.Context, e enums.TrustedEdge) httpx.ProxyRanges { return httpx.ShippedEdgeRanges(e, "") }
		})
		if got := system(t, rp, false); !got.has("Trusted proxy ranges", enums.HealthStatusWarn, "restart the app") {
			t.Fatalf("%+v", got.Health)
		}
	})
	t.Run("no factory behind an edge", func(t *testing.T) {
		rp := on(t, "ada", nil, func(o *Options) { o.Visitors = plain })
		if got := system(t, rp, false); got.has("Trusted proxy ranges", enums.HealthStatusOK, "") {
			t.Fatalf("%+v", got.Health)
		}
	})
	for _, c := range []struct {
		name     string
		visitors *httpx.VisitorFactory
		given    enums.TrustedEdge
		want     string
	}{
		{"a trusted edge the factory reads no edge behind", plain, enums.TrustedEdgeAWS, "behind no edge network"},
		{"another trusted edge", cloudflare, enums.TrustedEdgeAWS, "behind cloudflare"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := New(Options{SecretKey: testSecret, Accounts: NewMemoryAccountStore(), Visitors: c.visitors, Firewall: Firewall{TrustedEdge: c.given}})
			if !errors.Is(err, ErrInvalidOptions) || !strings.Contains(err.Error(), c.want) {
				t.Fatal(err)
			}
		})
	}
}

var _ edge.TrustedBotFunc = verifiedBots{}.IsVerified

// unrecorded is an edge state store that cannot record a sync.
type unrecorded struct{ edge.StateRepository }

func (unrecorded) Record(context.Context, edge.SyncResult, time.Time) error { return errBroken }
