package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// The pages after the sign-in beyond what the contract's cases show: the
// stores failing, the edge firewalls in each state, the query's checks
// and the System page's health checks.

// brokenRules fails the methods named.
type brokenRules struct {
	rules.RuleRepository
	fail string
}

func (b brokenRules) Count(ctx context.Context, t enums.RuleType) (int, error) {
	if strings.Contains(b.fail, "Count") {
		return 0, errBroken
	}
	return b.RuleRepository.Count(ctx, t)
}

func (b brokenRules) List(ctx context.Context, t enums.RuleType, limit, offset int) ([]rules.Rule, error) {
	if strings.Contains(b.fail, "List") {
		return nil, errBroken
	}
	return b.RuleRepository.List(ctx, t, limit, offset)
}

func (b brokenRules) Find(ctx context.Context, ip string) (*rules.Rule, error) {
	if strings.Contains(b.fail, "Find") {
		return nil, errBroken
	}
	return b.RuleRepository.Find(ctx, ip)
}

type brokenLogs struct{ logs.Repository }

func (brokenLogs) Query(context.Context, logs.Query) ([]logs.Entry, error) { return nil, errBroken }
func (brokenLogs) Count(context.Context, logs.Query) (int, error)          { return 0, errBroken }

type brokenSettings struct{ settingsStore }

type settingsStore interface {
	All(ctx context.Context) (map[string]any, error)
	Get(ctx context.Context, key string) (any, bool, error)
	Put(ctx context.Context, values map[string]any) error
	Forget(ctx context.Context, keys ...string) error
}

func (brokenSettings) All(context.Context) (map[string]any, error) { return nil, errBroken }

// brokenEdge fails Syncs, Holders or both.
type brokenEdge struct {
	edge.StateRepository
	fail string
}

func (b brokenEdge) Syncs(ctx context.Context) ([]edge.SyncRecord, error) {
	if strings.Contains(b.fail, "Syncs") {
		return nil, errBroken
	}
	return b.StateRepository.Syncs(ctx)
}

func (b brokenEdge) Holders(ctx context.Context, cidrs []string) (map[string][]string, error) {
	if strings.Contains(b.fail, "Holders") {
		return nil, errBroken
	}
	return b.StateRepository.Holders(ctx, cidrs)
}

type brokenAudit struct{ AuditStore }

func (brokenAudit) Query(context.Context, AuditQuery) ([]AuditEntry, error) { return nil, errBroken }
func (brokenAudit) Count(context.Context, AuditQuery) (int, error)          { return 0, errBroken }

// on returns a client of the seed signed in as user, its firewall changed
// by change.
func on(t *testing.T, user string, change func(f *firewall), opts ...func(*Options)) *replay {
	t.Helper()
	rp, _ := client(t, opts...)
	if change != nil {
		change(&rp.f.panel.firewall)
	}
	return rp.as(user)
}

func TestTheStoresFailing(t *testing.T) {
	for _, c := range []struct {
		name, path string
		change     func(f *firewall)
	}{
		{"dashboard: rules", "/api/dashboard", func(f *firewall) { f.Rules = brokenRules{f.Rules, "Count"} }},
		{"dashboard: settings", "/api/dashboard", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"dashboard: pipeline", "/api/dashboard", func(f *firewall) {
			f.Pipeline = func(context.Context) (*pipeline.Layout, error) { return nil, errBroken }
		}},
		{"rules: list", "/api/rules", func(f *firewall) { f.Rules = brokenRules{f.Rules, "List"} }},
		{"rules: count", "/api/rules", func(f *firewall) { f.Rules = brokenRules{f.Rules, "Count"} }},
		{"rules: an address", "/api/rules?ip=1.0.0.50", func(f *firewall) { f.Rules = brokenRules{f.Rules, "Find"} }},
		{"rule", "/api/rules/1.0.0.50", func(f *firewall) { f.Rules = brokenRules{f.Rules, "Find"} }},
		{"logs", "/api/logs", func(f *firewall) { f.Logs = brokenLogs{f.Logs} }},
		{"settings", "/api/settings", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			rp := on(t, "ada", c.change)
			rp.expect(rp.call(http.MethodGet, c.path, nil), http.StatusInternalServerError)
		})
	}
	t.Run("audit", func(t *testing.T) {
		rp := on(t, "ada", nil)
		rp.f.panel.audit = brokenAudit{rp.f.panel.audit}
		rp.expect(rp.call(http.MethodGet, "/api/audit", nil), http.StatusInternalServerError)
	})
	t.Run("users", func(t *testing.T) {
		rp, fs := client(t)
		rp.as("ada")
		fs.accounts.fail = failOn("All", 0, errBroken)
		rp.expect(rp.call(http.MethodGet, "/api/users", nil), http.StatusInternalServerError)
		fs.accounts.fail = nil
		fs.policy.broken = true
		rp.expect(rp.call(http.MethodGet, "/api/users", nil), http.StatusInternalServerError)
	})
	// The edge's place of each ban is left out rather than failing the
	// list, and said in the log.
	t.Run("rules: the edge state", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) { f.EdgeState = brokenEdge{f.EdgeState, "Holders"} })
		var body struct {
			Data []struct {
				Edge *ruleEdge `json:"edge"`
			} `json:"data"`
		}
		w := rp.call(http.MethodGet, "/api/rules", nil)
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != http.StatusOK || len(body.Data) == 0 || slices.ContainsFunc(body.Data, func(r struct {
			Edge *ruleEdge `json:"edge"`
		}) bool {
			return r.Edge != nil
		}) || !strings.Contains(rp.f.logs.String(), "the edge state cannot be read") {
			t.Fatalf("%d %s %s", w.Code, w.Body, rp.f.logs)
		}
	})
	// The edge page says what it cannot read.
	t.Run("edge", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) {
			f.Settings = brokenSettings{f.Settings}
			f.EdgeState = brokenEdge{f.EdgeState, "Syncs"}
		})
		w := rp.call(http.MethodGet, "/api/edge", nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"problems":{"edge":"an error"}`) || !strings.Contains(w.Body.String(), `"syncs":null`) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	})
}

func TestTheListsQueries(t *testing.T) {
	rp := on(t, "ada", nil)
	long := strings.Repeat("a", 192)
	for _, c := range []struct {
		path  string
		body  any
		field string
		want  string
	}{
		{"/api/logs?since=yesterday", nil, "since", "The since field format is invalid."},
		{"/api/logs?until=2026-02-30", nil, "until", "The until field must be a valid date."},
		{"/api/logs?page=two", nil, "page", "The page field must be an integer."},
		{"/api/logs?page=99999999999999999999", nil, "page", "The page field must be an integer."},
		{"/api/logs?page=0", nil, "page", "The page field must be at least 1."},
		{"/api/logs?ip=nowhere", nil, "ip", `"nowhere" is not a valid IP address.`},
		{"/api/logs", map[string]any{"ip": 7}, "ip", "The ip field must be a string."},
		{"/api/audit?actor=" + long, nil, "actor", "The actor field must not be greater than 191 characters."},
	} {
		w := rp.call(http.MethodGet, c.path, c.body)
		var body struct {
			Errors map[string][]string `json:"errors"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != http.StatusUnprocessableEntity || len(body.Errors[c.field]) != 1 || body.Errors[c.field][0] != c.want {
			t.Errorf("%s: %d %s", c.path, w.Code, w.Body)
		}
	}
	// The hour 24 and the second 60 roll over, as PHP's strtotime has
	// them; the hour 25 is no date.
	for value, want := range map[string]string{
		"2026-12-01T24:00":       "2026-12-02T00:00:00Z",
		"2026-12-01T24:30+02:00": "2026-12-01T22:30:00Z",
		"2026-12-31T23:59:60Z":   "2027-01-01T00:00:00Z",
		"2026-12-01T25:00":       "0001-01-01T00:00:00Z",
	} {
		q := newListQuery(map[string]any{"since": value})
		if got := q.time("since").UTC().Format(time.RFC3339); got != want {
			t.Errorf("%s: %s, want %s", value, got, want)
		}
	}
	// An offset without a colon, and fractions of a second.
	for _, since := range []string{"2026-12-01T10:00+0200", "2026-12-01T08:00:00.5Z", "2026-12-01"} {
		if w := rp.send(http.MethodGet, "/api/logs", map[string]string{"since": since}, nil, nil, true); w.Code != http.StatusOK {
			t.Errorf("%s: %d %s", since, w.Code, w.Body)
		}
	}
}

// edgeSetting stores settings as the panel's Settings page would, the
// credentials sealed.
func edgeSetting(t *testing.T, f *firewall, values map[string]any) {
	t.Helper()
	update := actions.NewUpdateSettings(f.Settings, f.Schema, actions.UpdateSettingsConfig{Static: f.defaults, Secrets: f.SettingsSecrets})
	if _, err := update.Update(context.Background(), values, nil); err != nil {
		t.Fatal(err)
	}
}

// systemBody is what the tests read of the System page.
type systemBody struct {
	Install, Features, Variables []SystemRow
	Storage                      []StorageEntry
	Health                       struct {
		Network bool
		Counts  map[string]int
		Checks  []HealthCheck
	}
	ConfigFile *string `json:"config_file"`
}

func system(t *testing.T, rp *replay, network bool) systemBody {
	t.Helper()
	w := rp.call(http.MethodGet, "/api/system", nil)
	if network {
		w = rp.call(http.MethodPost, "/api/system/network-checks", nil)
	}
	rp.expect(w, http.StatusOK)
	var body systemBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// has reports whether the checks have a line of status whose label and
// detail hold label and detail.
func (b systemBody) has(label string, status enums.HealthStatus, detail string) bool {
	return slices.ContainsFunc(b.Health.Checks, func(c HealthCheck) bool {
		return c.Label == label && c.Status == status && strings.Contains(c.Detail, detail)
	})
}

func (b systemBody) feature(id string) SystemRow {
	i := slices.IndexFunc(b.Features, func(r SystemRow) bool { return r.ID == id })
	if i < 0 {
		return SystemRow{}
	}
	return b.Features[i]
}

func TestTheEdgeFirewallsInEachState(t *testing.T) {
	rp := on(t, "ada", nil)
	f := &rp.f.panel.firewall
	edgeSetting(t, f, map[string]any{
		"edge.drivers": []any{"CloudFlare", "gcp", "nope", "aws", "azure", "cloudflare"},
		// Azure: every credential; IPv6 left out, so it holds no IPv6 ban.
		"edge.providers.azure.tenant_id": "0f3c1d2e-4a5b-4c6d-8e7f-9a0b1c2d3e4f", "edge.providers.azure.client_id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"edge.providers.azure.client_secret": "azure-secret-value", "edge.providers.azure.subscription_id": "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e",
		"edge.providers.azure.resource_group": "group", "edge.providers.azure.policy_name": "policy",
		// Google: a key that is not one.
		"edge.providers.google.credentials": "not a key", "edge.providers.google.project_id": "project",
		"edge.providers.google.ipv4_group": "v4",
	})

	var page struct {
		Drivers  []string          `json:"drivers"`
		Problems map[string]string `json:"problems"`
	}
	w := rp.call(http.MethodGet, "/api/edge", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	if !slices.Equal(page.Drivers, []string{"cloudflare", "google", "nope", "aws", "azure"}) ||
		!strings.Contains(page.Problems["nope"], "is not an edge driver") ||
		!strings.Contains(page.Problems["aws"], "The AWS WAF edge needs") ||
		page.Problems["google"] == "" || page.Problems["cloudflare"] != "" || page.Problems["azure"] != "" ||
		strings.Contains(w.Body.String(), "azure-secret-value") {
		t.Fatalf("%s", w.Body)
	}

	// Each ban against two drivers: held by Cloudflare only ("partial"),
	// an IPv6 ban Azure cannot hold ("unsupported").
	var list struct {
		Data []struct {
			IP   string    `json:"ip"`
			Edge *ruleEdge `json:"edge"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rp.call(http.MethodGet, "/api/rules", nil).Body.Bytes(), &list)
	states := map[string]ruleEdge{}
	for _, r := range list.Data {
		if r.Edge != nil {
			states[r.IP] = *r.Edge
		}
	}
	if s := states["1.0.0.50"]; s.State != "partial" || s.Providers["cloudflare"] != "synced" || s.Providers["azure"] != "pending" || s.Providers["aws"] != "pending" {
		t.Errorf("1.0.0.50: %+v", s)
	}
	if s := states["2001:db8:ff::7"]; s.Providers["azure"] != "excluded" || s.Reason == nil {
		t.Errorf("2001:db8:ff::7: %+v", s)
	}

	body := system(t, rp, false)
	if body.feature("edge_azure").Value != "ready" || body.feature("edge_aws").Value != "incomplete" || body.feature("edge_google").Value != "incomplete" ||
		!body.has("Edge nope", enums.HealthStatusFail, "is not an edge driver") || !body.has("Edge azure", enums.HealthStatusOK, "credentials set") {
		t.Fatalf("%+v", body)
	}
}

// A stored credential that no longer opens (the secret key changed): the
// edge says so, and so do the health checks.
func TestAnUnreadableCredential(t *testing.T) {
	rp := on(t, "ada", nil)
	f := &rp.f.panel.firewall
	if err := f.Settings.Put(context.Background(), map[string]any{"edge.providers.cloudflare.api_token": "sealed with another key"}); err != nil {
		t.Fatal(err)
	}
	var page struct {
		Problems map[string]string `json:"problems"`
	}
	_ = json.Unmarshal(rp.call(http.MethodGet, "/api/edge", nil).Body.Bytes(), &page)
	if page.Problems["cloudflare"] == "" {
		t.Fatalf("%v", page)
	}
	body := system(t, rp, false)
	if !body.has("Stored credentials", enums.HealthStatusFail, "edge.providers.cloudflare.api_token") || !body.has("Edge cloudflare", enums.HealthStatusFail, "") {
		t.Fatalf("%+v", body.Health)
	}
}

func TestAnEdgeWithoutCredentials(t *testing.T) {
	rp := on(t, "ada", nil)
	if err := rp.f.panel.firewall.Settings.Forget(context.Background(), "edge.providers.cloudflare.api_token", "edge.providers.cloudflare.account_id", "edge.providers.cloudflare.list_id"); err != nil {
		t.Fatal(err)
	}
	var page struct {
		Problems map[string]string `json:"problems"`
	}
	_ = json.Unmarshal(rp.call(http.MethodGet, "/api/edge", nil).Body.Bytes(), &page)
	if !strings.Contains(page.Problems["cloudflare"], "The Cloudflare edge has no credentials") {
		t.Fatalf("%v", page)
	}
}

func TestTheNetworkChecks(t *testing.T) {
	rp := on(t, "ada", nil, func(o *Options) { o.Firewall.EdgeHTTP = &fakeEdge{items: []string{"1.0.0.50"}} })
	if body := system(t, rp, true); !body.Health.Network || !body.has("Edge cloudflare", enums.HealthStatusOK, "answered: 1 entry held") {
		t.Fatalf("%+v", body.Health)
	}
	rp = on(t, "ada", nil, func(o *Options) { o.Firewall.EdgeHTTP = &fakeEdge{fail: context.DeadlineExceeded} })
	if body := system(t, rp, true); !body.has("Edge cloudflare", enums.HealthStatusFail, "context deadline exceeded") {
		t.Fatalf("%+v", body.Health)
	}
}

// A verified crawler is never pushed: a lookup that fails fails the list's
// edge column, not the list.
func TestTheTrustedBotsLookupFailing(t *testing.T) {
	rp := on(t, "ada", func(f *firewall) {
		f.TrustedBots = func(context.Context, string) (bool, error) { return false, errBroken }
	})
	rp.expect(rp.call(http.MethodGet, "/api/rules", nil), http.StatusOK)
	if !strings.Contains(rp.f.logs.String(), "the edge state cannot be read") {
		t.Fatal(rp.f.logs)
	}
}

// A schema whose never_block takes any name (an app's own): the exclusions
// cannot be built, which the edge column passes over and the health checks
// report.
func TestExclusionsThatCannotBeBuilt(t *testing.T) {
	names, _ := settings.NewSetting("edge.never_block", enums.SettingTypeNames, settings.Bounds{})
	defaults := DefaultSettings()
	defaults["edge.never_block"] = []string{"not an address"}
	rp := on(t, "ada", nil, func(o *Options) {
		o.Firewall.Schema = settings.DefaultSchema().With(names)
		o.Firewall.Defaults = defaults
	})
	if err := rp.f.panel.firewall.Settings.Forget(context.Background(), "edge.never_block"); err != nil {
		t.Fatal(err)
	}
	rp.expect(rp.call(http.MethodGet, "/api/rules", nil), http.StatusOK)
	if body := system(t, rp, false); !body.has("Edge exclusions and cap", enums.HealthStatusFail, "never_block") {
		t.Fatalf("%+v", body.Health)
	}
}

func TestTheHealthChecks(t *testing.T) {
	t.Run("as given", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) {
			f.Environment = fixtureEnvironment()
			f.Environment.Checks = func(context.Context) []HealthCheck {
				return []HealthCheck{{Label: "Database", Status: enums.HealthStatusOK, Detail: "answers"}}
			}
		})
		body := system(t, rp, false)
		if body.Health.Checks[0].Label != "Database" || body.feature("database").Value != "memory" || len(body.Variables) != 8 ||
			body.Storage[0].Store == nil || *body.ConfigFile != "setup.ConfigFromEnv" || *body.Install[3].Env != "SHIELDON_PANEL_PATH" {
			t.Fatalf("%+v", body)
		}
	})
	t.Run("the settings unreadable", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) { f.Settings = brokenSettings{f.Settings} })
		if body := system(t, rp, false); !body.has("Settings (defaults and stored settings)", enums.HealthStatusFail, "an error") ||
			!body.has("Inspection pipeline order", enums.HealthStatusSkip, "needs the settings") {
			t.Fatalf("%+v", body.Health)
		}
	})
	t.Run("no pipeline, nothing stored, no owner", func(t *testing.T) {
		seed := readSeed(t)
		for i := range seed.Users {
			if seed.Users[i].Role == "owner" {
				seed.Users[i].Role = "admin"
			}
		}
		seed.Settings, seed.Edge.Syncs = nil, nil
		f := seeded(t, seed, func(o *Options) { o.Firewall.Pipeline = nil })
		fa := &faultyAccounts{AccountStore: f.panel.accounts.store}
		f.panel.accounts.store = fa
		rp := (&replay{t: t, f: f, seed: seed, cookies: map[string]*http.Cookie{}, captures: map[string]any{}}).as("ada")
		body := system(t, rp, false)
		if !body.has("Inspection pipeline order", enums.HealthStatusSkip, "no pipeline") || !body.has("Edge firewalls", enums.HealthStatusOK, "none configured") ||
			!body.has("Admin panel sign-in", enums.HealthStatusWarn, "no Owner yet") || body.has("Stored credentials", enums.HealthStatusOK, "") ||
			body.Storage[1].Driver == nil || *body.Storage[1].Driver != "memory" {
			t.Fatalf("%+v", body)
		}
		var dashboard struct {
			Status struct{ Stages []string } `json:"status"`
		}
		_ = json.Unmarshal(rp.call(http.MethodGet, "/api/dashboard", nil).Body.Bytes(), &dashboard)
		if dashboard.Status.Stages == nil || len(dashboard.Status.Stages) != 0 {
			t.Fatalf("%+v", dashboard)
		}
		// The accounts cannot be read.
		fa.fail = func(m string) error {
			if m == "All" {
				return errBroken
			}
			return nil
		}
		if body := system(t, rp, false); !body.has("Admin panel sign-in", enums.HealthStatusFail, "cannot be read") {
			t.Fatalf("%+v", body.Health)
		}
	})
	t.Run("the pipeline unreadable", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) {
			f.Pipeline = func(context.Context) (*pipeline.Layout, error) { return nil, errBroken }
		})
		if body := system(t, rp, false); !body.has("Inspection pipeline order", enums.HealthStatusFail, "an error") || body.feature("pipeline").Value != nil {
			t.Fatalf("%+v", body.Health)
		}
	})
	t.Run("stages gone, an app's stage", func(t *testing.T) {
		app := pipeline.Entry{Stage: inspection.ForType("example.com/app/guard.CountryRule"), Source: enums.StageSourceApp, TypeName: "example.com/app/guard.CountryRule"}
		layout, err := pipeline.Arrange([]pipeline.Entry{app}, nil, nil, pipeline.Stored{})
		if err != nil {
			t.Fatal(err)
		}
		rp := on(t, "ada", func(f *firewall) {
			f.Pipeline = func(context.Context) (*pipeline.Layout, error) { return layout, nil }
			stored := map[string]any{pipeline.SettingOrder: []string{"gone", app.ID()}, pipeline.SettingEnabled: []string{}, pipeline.SettingDisabled: []string{}}
			if err := f.Settings.Put(context.Background(), stored); err != nil {
				t.Fatal(err)
			}
		})
		if body := system(t, rp, false); !body.has("", enums.HealthStatusWarn, "stages that are gone (gone)") {
			t.Fatalf("%+v", body.Health)
		}
		var dashboard struct {
			Status struct{ Stages []string } `json:"status"`
		}
		_ = json.Unmarshal(rp.call(http.MethodGet, "/api/dashboard", nil).Body.Bytes(), &dashboard)
		if !slices.Equal(dashboard.Status.Stages, []string{"CountryRule"}) {
			t.Fatalf("%+v", dashboard)
		}
	})
	t.Run("an unknown CAPTCHA driver, a dry run, failed syncs", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) {
			f.CaptchaDrivers = []string{"image"}
			_ = f.EdgeState.Record(context.Background(), edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Error: "Cloudflare refused: 403"}, seedNow)
		})
		edgeSetting(t, &rp.f.panel.firewall, map[string]any{"edge.dry_run": true})
		body := system(t, rp, false)
		if !body.has("CAPTCHA driver", enums.HealthStatusFail, "pow is not one of image") || !body.has("Edge dry run", enums.HealthStatusWarn, "") ||
			!body.has("Edge last sync cloudflare", enums.HealthStatusWarn, ": Cloudflare refused: 403") {
			t.Fatalf("%+v", body.Health)
		}
	})
	t.Run("the edge state", func(t *testing.T) {
		rp := on(t, "ada", func(f *firewall) { f.EdgeState = brokenEdge{f.EdgeState, "Syncs"} })
		if body := system(t, rp, false); !body.has("Edge sync state", enums.HealthStatusWarn, "cannot be read") {
			t.Fatalf("%+v", body.Health)
		}
		rp = on(t, "ada", func(f *firewall) { f.EdgeState = nil })
		rp.f.panel.firewall = newFirewall(Firewall{Pipeline: rp.f.panel.firewall.Pipeline}, testSecret, rp.f.clock)
		edgeSetting(t, &rp.f.panel.firewall, map[string]any{"edge.drivers": []any{"cloudflare"}})
		if body := system(t, rp, false); !body.has("Edge sync state", enums.HealthStatusWarn, "no sync yet") {
			t.Fatalf("%+v", body.Health)
		}
	})
}

func TestTheUsersPolicyIsInRoleOrder(t *testing.T) {
	rp := on(t, "ada", nil)
	_ = rp.f.panel.policy.SetRoles(context.Background(), []enums.Role{enums.RoleViewer, enums.RoleOwner, enums.RoleAdmin}, seedNow)
	var body struct {
		Policy struct{ Roles []string } `json:"policy"`
	}
	_ = json.Unmarshal(rp.call(http.MethodGet, "/api/users", nil).Body.Bytes(), &body)
	if !slices.Equal(body.Policy.Roles, []string{"owner", "admin", "viewer"}) {
		t.Fatalf("%+v", body)
	}
}

func TestTheSettingsPage(t *testing.T) {
	// Without edge_credentials:view, no credential is listed.
	seed := readSeed(t)
	none := []string{"settings:view"}
	seed.Users = append(seed.Users, seedUser{ID: 6, Username: "sam", Name: "Sam", Role: "viewer", Permissions: &none, Password: "sam sample passphrase", CreatedAt: seedNow, UpdatedAt: seedNow})
	f := seeded(t, seed)
	rp := (&replay{t: t, f: f, seed: seed, cookies: map[string]*http.Cookie{}, captures: map[string]any{}}).as("sam")
	// A probe group the catalogue lost is still offered while it is held.
	if err := f.panel.firewall.Settings.Put(context.Background(), map[string]any{"probes.disabled_groups": []any{"retired"}}); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Settings []settingBody `json:"settings"`
	}
	w := rp.call(http.MethodGet, "/api/settings", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if strings.Contains(w.Body.String(), "api_token") {
		t.Fatalf("%s", w.Body)
	}
	i := slices.IndexFunc(body.Settings, func(s settingBody) bool { return s.Key == "probes.disabled_groups" })
	if i < 0 || !slices.Contains(body.Settings[i].Choices, "retired") || !slices.Contains(body.Settings[i].Choices, "dotfiles") {
		t.Fatalf("%+v", body.Settings[i])
	}
}

func TestThePanelSchemaTakesApprovalRequestedOnce(t *testing.T) {
	schema := PanelSchema(nil)
	if PanelSchema(schema) != schema {
		t.Fatal("extended twice")
	}
	events, _ := schema.Setting("notifications.events")
	if !slices.Contains(events.Choices(), "approval_requested") {
		t.Fatal(events.Choices())
	}
	if !slices.Contains(SQLTables(), "panel_audit") {
		t.Fatal(SQLTables())
	}
}
