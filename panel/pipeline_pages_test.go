package panel

import (
	"context"
	"crypto/tls"
	"net/http"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
)

// The Rule components page's reading operations beyond what the
// contract's cases show: the stores failing, a component that does not
// fit, the input's checks, the dry run of every stage and the app's.

// brokenComponents leaves out component 7, which does not fit, and fails
// the methods named.
type brokenComponents struct {
	components.Repository
	fail string
}

func (b brokenComponents) Survey(ctx context.Context) ([]*components.Component, map[int64]string, error) {
	if strings.Contains(b.fail, "Survey") {
		return nil, nil, errBroken
	}
	fit, _, err := b.Repository.Survey(ctx)
	return fit, map[int64]string{7: "The component does not fit."}, err
}

func (b brokenComponents) Version(ctx context.Context) (string, error) {
	if strings.Contains(b.fail, "Version") {
		return "", errBroken
	}
	return b.Repository.Version(ctx)
}

// appStage is an app's stage the panel knows nothing of but its
// description.
type appStage struct{}

func (appStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

func (appStage) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID: "geo", Name: "Countries", Description: "Denies some countries.", Cost: enums.StageCostMemory,
		Translations: map[string]inspection.Translation{"fr": {Name: "Pays", Description: "Refuse des pays."}},
	}
}

// withApp puts the app's stage first in the configured pipeline.
func withApp(f *firewall) {
	base := f.Pipeline
	f.Pipeline = func(ctx context.Context) (*pipeline.Layout, error) {
		layout, _ := base(ctx)
		configured := []pipeline.Entry{{Stage: appStage{}.Describe(), Source: enums.StageSourceApp, TypeName: "example.com/app.Geo"}}
		configured = append(configured, layout.Reset().Enabled()...)
		return pipeline.Arrange(configured, nil, nil, pipeline.Stored{})
	}
}

func TestThePipelineFailing(t *testing.T) {
	for _, c := range []struct {
		name, method, path string
		change             func(f *firewall)
	}{
		{"pipeline: settings", http.MethodGet, "/api/components", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"pipeline: the app's", http.MethodGet, "/api/components", func(f *firewall) {
			f.Pipeline = func(context.Context) (*pipeline.Layout, error) { return nil, errBroken }
		}},
		{"pipeline: components", http.MethodGet, "/api/components", func(f *firewall) { f.Components = brokenComponents{f.Components, "Survey"} }},
		{"pipeline: version", http.MethodGet, "/api/components", func(f *firewall) { f.Components = brokenComponents{f.Components, "Version"} }},
		{"check", http.MethodPost, "/api/components/pipeline/check", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"trial", http.MethodPost, "/api/components/trial", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"trial: an app's stage", http.MethodPost, "/api/components/trial", withApp},
		{"probes", http.MethodGet, "/api/components/probes", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"probe test", http.MethodPost, "/api/components/probes/test", func(f *firewall) { f.Settings = brokenSettings{f.Settings} }},
		{"probe test: the catalogue", http.MethodPost, "/api/components/probes/test", putSettings(t, map[string]any{"probes.patterns": []string{"/a/***"}})},
		{"trial: the catalogue", http.MethodPost, "/api/components/trial", putSettings(t, map[string]any{"probes.patterns": []string{"/a/***"}})},
	} {
		t.Run(c.name, func(t *testing.T) {
			rp := on(t, "ada", c.change)
			body := map[string]any{"ip": "203.0.113.9", "path": "/", "user_agent": "Mozilla/5.0"}
			if strings.HasSuffix(c.path, "/check") {
				body = map[string]any{"order": []string{}, "disabled": []string{}}
			}
			rp.expect(rp.call(c.method, c.path, body), http.StatusInternalServerError)
		})
	}
}

func TestThePipelinePage(t *testing.T) {
	rp := on(t, "ada", func(f *firewall) {
		withApp(f)
		f.Components = brokenComponents{Repository: f.Components}
		putSettings(t, map[string]any{pipeline.SettingEnabled: []string{"component:1", "component:7"}, pipeline.SettingOrder: []string{"gone", "component:7"}})(f)
	})
	body := w(answer(t, rp.call(http.MethodGet, "/api/components", nil), http.StatusOK))
	for _, want := range []string{
		`"broken":[{"enabled":true,"id":7,"message":"The component does not fit.","stage":"component:7"}]`,
		`"unknown":["gone"]`, `"translations":{"fr":{"description":"Refuse des pays.","name":"Pays"}}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}
}

func TestTheOrderCheck(t *testing.T) {
	rp := on(t, "ada", nil)
	many := make([]string, maxArrangement+1)
	for _, c := range []struct {
		body       map[string]any
		field, msg string
	}{
		{map[string]any{"order": many, "disabled": []string{}}, "order", "The order field must not have more than 500 items."},
		{map[string]any{"order": []any{"ip", 7}, "disabled": []string{}}, "order.1", "The order.1 field must be a string."},
		{map[string]any{"order": "ip", "disabled": []string{}}, "order", "The order field must be an array."},
		{map[string]any{"order": []string{"ip"}, "disabled": []string{}}, "order", "The order must name every stage of the pipeline once."},
	} {
		got := w(answer(t, rp.call(http.MethodPost, "/api/components/pipeline/check", c.body), http.StatusUnprocessableEntity))
		if !strings.Contains(got, `"`+c.field+`":["`+c.msg+`"]`) {
			t.Errorf("%v: %s", c.body, got)
		}
	}
}

func TestTheTrialInput(t *testing.T) {
	rp := on(t, "ada", nil)
	headers := map[string]any{}
	for i := range maxTrialHeaders + 1 {
		headers["x-"+string(rune('a'+i%26))+strings.Repeat("b", i)] = "1"
	}
	for _, c := range []struct {
		body       map[string]any
		field, msg string
	}{
		{map[string]any{"ip": "203.0.113.9", "method": "BREW"}, "method", "The selected method is invalid."},
		{map[string]any{"ip": "203.0.113.9", "path": "admin"}, "path", "The path field must start with one of the following: /."},
		{map[string]any{"ip": "203.0.113.9", "headers": headers}, "headers", "The headers field must not have more than 30 items."},
		{map[string]any{"ip": "203.0.113.9", "headers": map[string]any{"accept": 7}}, "headers.accept", "The headers.accept field must be a string."},
		{map[string]any{"ip": "203.0.113.9", "headers": map[string]any{"accept": strings.Repeat("a", 1025)}}, "headers.accept",
			"The headers.accept field must not be greater than 1024 characters."},
		{map[string]any{"ip": "203.0.113.9", "headers": "accept"}, "headers", "The headers field must be an array."},
		{map[string]any{"ip": "203.0.113.9", "order": []string{"ip"}, "disabled": []string{}}, "order", "The order must name every stage of the pipeline once."},
	} {
		got := w(answer(t, rp.call(http.MethodPost, "/api/components/trial", c.body), http.StatusUnprocessableEntity))
		if !strings.Contains(got, `"`+c.field+`":["`+c.msg+`"]`) {
			t.Errorf("%v: %s", c.body, got)
		}
	}
}

func TestTheTrialOfEveryStage(t *testing.T) {
	routes, _ := probes.NewStaticAppRoutes([]string{"/.env"})
	rp := on(t, "ada", func(f *firewall) {
		withApp(f)
		f.AppStage = func(id string) inspection.Stage {
			if id == "geo" {
				return appStage{}
			}
			return nil
		}
		f.Crawlers = checks.DefaultTrustedBots()
		f.ProbeGroups = probes.DefaultGroups()
		f.Routes = routes
		putSettings(t, map[string]any{
			"honeypot.ban_seconds": 0, "probes.disabled_groups": []string{"dotfiles", "wordpress"}, "probes.enabled_groups": []string{},
		})(f)
	})
	var stages []string
	all := answer(t, rp.call(http.MethodGet, "/api/components", nil), http.StatusOK)
	// The trusted crawlers' stage between the honeypot, which spares
	// none, and the probes.
	for _, stage := range all["stages"].([]any) {
		if id := stage.(map[string]any)["id"].(string); id != pipeline.IDTrustedBots {
			stages = append(stages, id)
			if id == pipeline.IDHoneypot {
				stages = append(stages, pipeline.IDTrustedBots)
			}
		}
	}
	// Every stage on, the user agent given as a header.
	body := map[string]any{"ip": "203.0.113.9", "path": "/.env", "headers": map[string]any{"User-Agent": "Mozilla/5.0", "Accept": "*/*"}, "order": stages, "disabled": []string{}}
	got := w(answer(t, rp.call(http.MethodPost, "/api/components/trial", body), http.StatusOK))
	for _, want := range []string{`{"action":null,"detail":null,"outcome":"passed","reason":null,"stage":"probes"}`, `"stage":"user_agent"`, `"outcome":"passed","reason":null,"stage":"geo"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	// An app's stage the app does not give.
	rp.f.panel.firewall.AppStage = func(string) inspection.Stage { return nil }
	rp.expect(rp.call(http.MethodPost, "/api/components/trial", body), http.StatusInternalServerError)
}

func TestTheStageCheckedBefore(t *testing.T) {
	off, _ := pipeline.Arrange(nil, builtinEntries(), nil, pipeline.Stored{})
	on, _ := off.Rearranged(off.IDs(), nil)
	if checkedBefore(off, pipeline.IDTrustedBots, pipeline.IDProbes) || checkedBefore(on, pipeline.IDProbes, pipeline.IDHoneypot) ||
		!checkedBefore(on, pipeline.IDTrustedBots, pipeline.IDProbes) {
		t.Fatal("the order")
	}
}

func TestTheProbeTest(t *testing.T) {
	routes, _ := probes.NewStaticAppRoutes([]string{"/.env"})
	rp := on(t, "ada", func(f *firewall) { f.Routes = routes })
	got := w(answer(t, rp.call(http.MethodPost, "/api/components/probes/test", map[string]any{"path": "/.env"}), http.StatusOK))
	if !strings.Contains(got, `"route":"/.env"`) || !strings.Contains(got, `"probe":false`) {
		t.Fatalf("%s", got)
	}
	got = w(answer(t, rp.call(http.MethodPost, "/api/components/probes/test", map[string]any{"path": "/a", "method": "GET 1"}), http.StatusUnprocessableEntity))
	if !strings.Contains(got, `"method":["The method field format is invalid."]`) {
		t.Fatalf("%s", got)
	}
	if hostOnly("example.com:8443") != "example.com" || hostOnly("[::1]") != "[::1]" {
		t.Fatal("the host")
	}
	r := &http.Request{TLS: &tls.ConnectionState{}}
	if scheme(r) != "https" {
		t.Fatal("the scheme")
	}
}
