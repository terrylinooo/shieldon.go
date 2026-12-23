package panel

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// ran is a stage that passes every request and notes its id.
type ran struct {
	id  string
	log *ranLog
}

type ranLog struct {
	mu  sync.Mutex
	ids []string
}

func (r ran) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	r.log.mu.Lock()
	defer r.log.mu.Unlock()
	r.log.ids = append(r.log.ids, r.id)
	return nil, nil
}

// f) The pages and the firewall agree: the stages the Rule components
// page and the dashboard show switched on, in their order, are those a
// firewall over the same catalog runs for a request, the components
// included, with the seed's order and switches stored.
func TestThePagesShowTheStagesTheFirewallRuns(t *testing.T) {
	log := &ranLog{}
	overrides := map[string]pipeline.Factory{}
	for _, stage := range pipeline.BuiltinStages() {
		id := stage.Describe().ID
		overrides[id] = func(context.Context, pipeline.Build) (inspection.Stage, error) { return ran{id: id, log: log}, nil }
	}
	rp := on(t, "ada", nil, func(o *Options) {
		catalog, err := pipeline.NewCatalog(pipeline.Config{
			Stages: seedSpecs(), Overrides: overrides, Components: o.Firewall.Catalog.Components(),
			Settings: settings.NewLoader(o.Firewall.Settings, DefaultSettings(), PanelSchema(nil)),
		})
		if err != nil {
			t.Fatal(err)
		}
		o.Firewall.Catalog = catalog
	})
	catalog := rp.f.panel.firewall.catalog
	ctx := context.Background()
	firewall := shieldon.NewFirewall(catalog.Pipeline())
	// A request no component matches: every stage runs.
	visitor, _ := inspection.NewVisitor(inspection.VisitorParams{IP: "198.51.100.7", Method: http.MethodGet, Path: "/", UserAgent: "Mozilla/5.0"})
	if verdict, err := firewall.Inspect(ctx, visitor); err != nil || !verdict.Undecided() {
		t.Fatalf("%v, %v", verdict, err)
	}
	stages, err := catalog.ResolveStages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var running, builtins []string
	for _, stage := range stages {
		switch s := stage.(type) {
		case *components.Stage:
			id, _ := s.Component().StageID()
			running = append(running, id)
		case ran:
			running, builtins = append(running, s.id), append(builtins, s.id)
		}
	}
	if !slices.Equal(builtins, log.ids) {
		t.Fatalf("ran %q, resolved %q", log.ids, builtins)
	}
	var shown []string
	for _, stage := range answer(t, rp.call(http.MethodGet, "/api/components", nil), http.StatusOK)["stages"].([]any) {
		if entry := stage.(map[string]any); entry["enabled"].(bool) {
			shown = append(shown, entry["id"].(string))
		}
	}
	if !slices.Equal(shown, running) || len(running) < 3 {
		t.Fatalf("the page shows %q, the firewall runs %q", shown, running)
	}
	var dashboard []string
	for _, name := range answer(t, rp.call(http.MethodGet, "/api/dashboard", nil), http.StatusOK)["status"].(map[string]any)["stages"].([]any) {
		dashboard = append(dashboard, name.(string))
	}
	layout, err := catalog.InForce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range layout.Enabled() {
		names = append(names, stageName(entry))
	}
	if !slices.Equal(dashboard, names) || len(names) != len(running) {
		t.Fatalf("the dashboard shows %q, the firewall runs %q", dashboard, names)
	}
}

// The System page tells a firewall whose stages cannot be built, and one
// that runs a pipeline built in code, which the switches do not reach.
func TestTheSystemPageOnTheFirewallsStages(t *testing.T) {
	rp := on(t, "ada", nil, func(o *Options) {
		catalog, err := pipeline.NewCatalog(pipeline.Config{
			Stages: seedSpecs(), Settings: settings.NewLoader(o.Firewall.Settings, DefaultSettings(), PanelSchema(nil)),
		})
		if err != nil {
			t.Fatal(err)
		}
		o.Firewall.Catalog = catalog
	})
	if body := system(t, rp, false); !body.has("Inspection pipeline stages", "fail", "rule_list: it needs Rules") {
		t.Fatalf("%+v", body.Health)
	}
	rp = on(t, "ada", nil, func(o *Options) {
		recipe := pipeline.Lazy(appStage{}, func(context.Context, pipeline.Build) (inspection.Stage, error) { return nil, errBroken })
		catalog, _ := pipeline.NewCatalog(pipeline.Config{
			Stages: []pipeline.Spec{recipe}, Settings: settings.NewLoader(o.Firewall.Settings, DefaultSettings(), PanelSchema(nil)), Counters: o.Counters,
		})
		o.Firewall.Catalog = catalog
	})
	if body := system(t, rp, false); !body.has("Inspection pipeline stages", "fail", "geo: an error") {
		t.Fatalf("%+v", body.Health)
	}
	rp = on(t, "ada", nil, func(o *Options) {
		recipe := pipeline.Lazy(appStage{}, func(context.Context, pipeline.Build) (inspection.Stage, error) { return nil, errBroken })
		catalog, _ := pipeline.NewCatalog(pipeline.Config{Stages: []pipeline.Spec{recipe}, Settings: brokenLoader{}})
		o.Firewall.Catalog = catalog
	})
	if body := system(t, rp, false); !body.has("Inspection pipeline stages", "fail", "cannot build its stages: an error") {
		t.Fatalf("%+v", body.Health)
	}
	rp = on(t, "ada", nil, func(o *Options) {
		o.Firewall.Catalog = nil
		o.Firewall.Pipeline = inspection.NewInspectionPipeline(appStage{}, CountryRule{})
	})
	body := system(t, rp, false)
	if !body.has("Inspection pipeline switches", "warn", "do not apply") || body.has("Inspection pipeline stages", "", "") {
		t.Fatalf("%+v", body.Health)
	}
	shown := answer(t, rp.call(http.MethodGet, "/api/components", nil), http.StatusOK)["stages"].([]any)
	if !slices.ContainsFunc(shown, func(stage any) bool {
		entry := stage.(map[string]any)
		return entry["id"] == "geo" && entry["enabled"] == true && entry["source"] == "app"
	}) {
		t.Fatalf("%v", shown)
	}
	// A pipeline built in code whose stage does not describe itself.
	pipelineOf := Firewall{Pipeline: inspection.NewInspectionPipeline(typed[int]{})}
	if _, err := New(Options{SecretKey: testSecret, Accounts: NewMemoryAccountStore(), Firewall: pipelineOf}); err == nil || !strings.Contains(err.Error(), "Firewall.Pipeline") {
		t.Fatal("no error")
	}
}

// brokenLoader cannot read the settings.
type brokenLoader struct{}

func (brokenLoader) Load(context.Context) (*settings.Settings, error) { return nil, errBroken }

// typed is a generic stage, whose type name is no stage id.
type typed[T any] struct{}

func (typed[T]) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// The panel stores the switches where the firewall reads them: given a
// catalog, its stores are the panel's, and other ones are refused, as is
// a catalog's pipeline without its catalog.
func TestThePanelSharesTheCatalogsStores(t *testing.T) {
	store := storage.NewInMemorySettingsRepository()
	ruleStore := storage.NewInMemoryRuleRepository(clock.System{})
	catalog, err := pipeline.NewCatalog(pipeline.Config{Settings: settings.NewLoader(store, nil, nil), Rules: ruleStore})
	if err != nil {
		t.Fatal(err)
	}
	fw, err := newFirewall(Firewall{Catalog: catalog}, testSecret, clock.System{})
	if err != nil || fw.Settings != store || fw.Rules != ruleStore {
		t.Fatalf("%v: the catalog's stores not taken", err)
	}
	for _, c := range []struct {
		name string
		f    Firewall
		want string
	}{
		{"another settings store", Firewall{Catalog: catalog, Settings: storage.NewInMemorySettingsRepository()}, "Firewall.Settings is not the store"},
		{"another rules store", Firewall{Catalog: catalog, Settings: store, Rules: storage.NewInMemoryRuleRepository(clock.System{})}, "Firewall.Rules is not the store"},
		{"a catalog's pipeline", Firewall{Pipeline: catalog.Pipeline()}, "give that catalog as Firewall.Catalog"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := New(Options{SecretKey: testSecret, Accounts: NewMemoryAccountStore(), Firewall: c.f})
			if !errors.Is(err, ErrInvalidOptions) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// A catalog over a source that is no loader: the panel's own store, or
	// one in memory.
	other := mustCatalog(t, pipeline.Config{Settings: brokenLoader{}})
	given := storage.NewInMemorySettingsRepository()
	if fw, err := newFirewall(Firewall{Catalog: other, Settings: given}, testSecret, clock.System{}); err != nil || fw.Settings != given {
		t.Fatalf("%v", err)
	}
	if fw, err := newFirewall(Firewall{Catalog: other}, testSecret, clock.System{}); err != nil || fw.Settings == nil {
		t.Fatalf("%v", err)
	}
	// A loader over a store the panel cannot write: refused, but for that
	// same store.
	readable := mustCatalog(t, pipeline.Config{Settings: settings.NewLoader(readOnly{}, nil, nil)})
	if _, err := newFirewall(Firewall{Catalog: readable}, testSecret, clock.System{}); !errors.Is(err, ErrInvalidOptions) || !strings.Contains(err.Error(), "cannot store them") {
		t.Fatalf("got %v", err)
	}
	if _, err := newFirewall(Firewall{Catalog: readable, Settings: storage.NewInMemorySettingsRepository()}, testSecret, clock.System{}); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("got %v", err)
	}
}

func mustCatalog(t *testing.T, cfg pipeline.Config) *pipeline.Catalog {
	t.Helper()
	catalog, err := pipeline.NewCatalog(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

// readOnly is a store of settings a loader reads, no repository.
type readOnly struct{}

func (readOnly) All(context.Context) (map[string]any, error) { return nil, nil }

// uncomparable is a store whose type cannot be compared.
type uncomparable struct{ m map[string]any }

func TestSameStores(t *testing.T) {
	a := storage.NewInMemorySettingsRepository()
	for _, c := range []struct {
		a, b any
		want bool
	}{
		{a, a, true},
		{a, storage.NewInMemorySettingsRepository(), false},
		{a, readOnly{}, false},
		{nil, a, false},
		{uncomparable{m: map[string]any{}}, uncomparable{m: map[string]any{}}, false},
	} {
		if got := same(c.a, c.b); got != c.want {
			t.Errorf("same(%T, %T) = %v", c.a, c.b, got)
		}
	}
}

// The pages read the settings through the catalog's own loader, so they
// show the defaults and the schema the firewall reads them with; a
// Defaults or a Schema given beside it must be the loader's.
func TestThePanelReadsTheSettingsThroughTheCatalogsLoader(t *testing.T) {
	ctx := context.Background()
	store := storage.NewInMemorySettingsRepository()
	defaults := DefaultSettings()
	defaults["bans.temporary_seconds"] = 60
	loader := settings.NewLoader(store, defaults, PanelSchema(nil))
	catalog := mustCatalog(t, pipeline.Config{Settings: loader})
	fw, err := newFirewall(Firewall{Catalog: catalog}, testSecret, clock.System{})
	if err != nil || fw.loader != loader {
		t.Fatalf("%v: not the catalog's loader", err)
	}
	in, err := fw.settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if seconds, _ := in.Int("bans.temporary_seconds", 0); seconds != 60 {
		t.Fatalf("the panel's defaults, not the catalog's: %d", seconds)
	}
	// The same defaults and schema, given again, agree.
	if _, err := newFirewall(Firewall{Catalog: catalog, Defaults: defaults, Schema: settings.DefaultSchema()}, testSecret, clock.System{}); err != nil {
		t.Fatal(err)
	}
	narrow := settings.NewSchema(PanelSchema(nil).All()[:3], nil)
	broken := mustCatalog(t, pipeline.Config{Settings: settings.NewLoader(store, map[string]any{"rules.ip.deny_all": "x"}, PanelSchema(nil))})
	for _, c := range []struct {
		name string
		f    Firewall
		want string
	}{
		{"other defaults", Firewall{Catalog: catalog, Defaults: DefaultSettings()}, "Firewall.Defaults are not"},
		{"defaults that do not fit", Firewall{Catalog: catalog, Defaults: map[string]any{"rules.ip.deny_all": "x"}}, "Firewall.Defaults:"},
		{"another schema", Firewall{Catalog: catalog, Schema: narrow}, "Firewall.Schema is not"},
		{"a loader whose defaults do not fit", Firewall{Catalog: broken, Defaults: DefaultSettings()}, "Firewall.Catalog's settings defaults"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := newFirewall(c.f, testSecret, clock.System{})
			if !errors.Is(err, ErrInvalidOptions) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// A bound differs: another schema too.
	low, high := int64(1), int64(5)
	bounded, _ := settings.NewSetting("bans.temporary_seconds", enums.SettingTypeNullableInt, settings.Bounds{Min: &low, Max: &high})
	for _, schema := range []*settings.Schema{PanelSchema(nil).With(bounded)} {
		if _, err := newFirewall(Firewall{Catalog: catalog, Schema: schema}, testSecret, clock.System{}); !errors.Is(err, ErrInvalidOptions) {
			t.Fatalf("got %v", err)
		}
	}
}
