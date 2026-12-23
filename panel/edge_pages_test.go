package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/rules"
)

// The Edge firewalls page's reading operations beyond what the contract's
// cases show: the stores failing, the cap, the held entries the bans no
// longer stand for.

// edgeBans fails the edge's queries of the rules named.
type edgeBans struct {
	rules.RuleRepository
	fail string
}

func (b edgeBans) EdgeBans(ctx context.Context, manual bool, limit int, after *rules.Rule) ([]rules.Rule, error) {
	if b.fail == "EdgeBans" {
		return nil, errBroken
	}
	return b.RuleRepository.EdgeBans(ctx, manual, limit, after)
}

func (b edgeBans) CountEdgeBans(ctx context.Context) (int, error) {
	if strings.Contains(b.fail, "CountEdgeBans") {
		return 0, errBroken
	}
	return b.RuleRepository.CountEdgeBans(ctx)
}

func (b edgeBans) Find(ctx context.Context, ip string) (*rules.Rule, error) {
	if strings.Contains(b.fail, "Find") {
		return nil, errBroken
	}
	return b.RuleRepository.Find(ctx, ip)
}

// edgeEntries fails the edge state's entries named.
type edgeEntries struct {
	edge.StateRepository
	fail string
}

func (b edgeEntries) Entries(ctx context.Context, name, search string, limit, offset int) ([]string, error) {
	if strings.Contains(b.fail, "Entries") {
		return nil, errBroken
	}
	return b.StateRepository.Entries(ctx, name, search, limit, offset)
}

func (b edgeEntries) CountEntries(ctx context.Context, name, search string) (int, error) {
	if strings.Contains(b.fail, "Count") {
		return 0, errBroken
	}
	return b.StateRepository.CountEntries(ctx, name, search)
}

// answer decodes a reply's JSON.
func answer(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != status {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return body
}

// putSettings stores values over the seed's, unchecked.
func putSettings(t *testing.T, values map[string]any) func(f *firewall) {
	return func(f *firewall) {
		if err := f.Settings.Put(context.Background(), values); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheEdgeProviderTest(t *testing.T) {
	t.Run("the settings unreadable", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) { f.Settings = brokenSettings{f.Settings} })
		body := answer(t, rp.call(http.MethodPost, "/api/edge/test/cloudflare", nil), http.StatusOK)
		if body["ok"] != false || body["provider"] != "Cloudflare" || body["message"] == "" {
			t.Fatalf("%v", body)
		}
	})
	t.Run("the network failing", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) { f.EdgeHTTP.(*fakeEdge).fail = errors.New("no route to host") })
		body := answer(t, rp.call(http.MethodPost, "/api/edge/test/cloudflare", nil), http.StatusOK)
		if body["ok"] != false || body["message"] == "" {
			t.Fatalf("%v", body)
		}
	})
	t.Run("a provider not set up", func(t *testing.T) {
		rp := on(t, "ada", nil)
		body := answer(t, rp.call(http.MethodPost, "/api/edge/test/aws", nil), http.StatusOK)
		if body["ok"] != false || body["provider"] != "AWS WAF" || body["message"] == "" {
			t.Fatalf("%v", body)
		}
	})
}

func TestTheEdgeBlocklist(t *testing.T) {
	const list = "/api/edge/blocklist/cloudflare"
	t.Run("a search that is no address", func(t *testing.T) {
		rp := on(t, "ada", nil)
		body := answer(t, rp.call(http.MethodGet, list+"?search=zz", nil), http.StatusUnprocessableEntity)
		if !strings.Contains(w(body), "Search by an address") {
			t.Fatalf("%v", body)
		}
	})
	for _, c := range []struct {
		name, query string
		change      func(f *firewall)
	}{
		{"the settings", "", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"the held entries", "", func(f *firewall) { f.EdgeState = edgeEntries{f.EdgeState, "Entries"} }},
		{"the held entries counted", "?view=pending", func(f *firewall) { f.EdgeState = edgeEntries{f.EdgeState, "Count"} }},
		{"the bans", "", func(f *firewall) { f.Rules = edgeBans{f.Rules, "EdgeBans"} }},
		{"the holders", "", func(f *firewall) { f.EdgeState = brokenEdge{f.EdgeState, "Holders"} }},
		{"the syncs", "", func(f *firewall) { f.EdgeState = brokenEdge{f.EdgeState, "Syncs"} }},
		{"a held entry's ban", "", func(f *firewall) {
			f.Rules = edgeBans{f.Rules, "Find"}
			putSettings(t, map[string]any{"edge.max_entries": 1})(f)
		}},
		{"the bans counted", "", func(f *firewall) {
			f.Rules = edgeBans{f.Rules, "CountEdgeBans"}
			putSettings(t, map[string]any{"edge.max_entries": 1})(f)
		}},
	} {
		t.Run(c.name+" unreadable", func(t *testing.T) {
			rp := on(t, "ada", c.change)
			rp.expect(rp.call(http.MethodGet, list+c.query, nil), http.StatusInternalServerError)
		})
	}
	// Past the cap, a held entry whose ban the sync leaves out is removed
	// for it; one whose ban is kept off now is removed for that.
	t.Run("the cap and the exclusions", func(t *testing.T) {
		for _, c := range []struct {
			settings map[string]any
			want     []string
		}{
			{map[string]any{"edge.never_block": []string{"198.51.100.0/24", "1.0.0.50"}}, []string{"removing never_block", "kept", "removing no_ban"}},
			{map[string]any{"edge.max_entries": 1}, []string{"kept", "removing over_cap", "removing no_ban"}},
		} {
			rp := on(t, "ada", putSettings(t, c.settings))
			body := answer(t, rp.call(http.MethodGet, list, nil), http.StatusOK)
			var got []string
			for _, item := range body["data"].([]any) {
				item := item.(map[string]any)
				got = append(got, strings.TrimSpace(item["status"].(string)+" "+orText(item["reason"])))
			}
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("%v: %v", c.settings, got)
			}
		}
	})
	// A held range no ban stands for.
	t.Run("a held range", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) {
			held := []string{"1.2.3.0/24"}
			if err := f.EdgeState.Record(context.Background(), edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Held: held}, time.Now()); err != nil {
				t.Fatal(err)
			}
		})
		body := answer(t, rp.call(http.MethodGet, list, nil), http.StatusOK)
		item := body["data"].([]any)[0].(map[string]any)
		if item["address"] != "1.2.3.0/24" || item["reason"] != "no_ban" || item["rule"] != nil {
			t.Fatalf("%v", body)
		}
	})
}

func orText(v any) string {
	s, _ := v.(string)
	return s
}

// w is a reply's JSON as text.
func w(body map[string]any) string {
	data, _ := json.Marshal(body)
	return string(data)
}

func TestTheEdgeRangeCheck(t *testing.T) {
	rp := on(t, "ada", nil)
	body := answer(t, rp.call(http.MethodGet, "/api/edge/ranges/cloudflare/check", nil), http.StatusUnprocessableEntity)
	if !strings.Contains(w(body), "The ip field is required.") {
		t.Fatalf("%v", body)
	}
}
