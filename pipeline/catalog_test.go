package pipeline_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/dns"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// geoRule is a stage of the app's own.
type geoRule struct{}

func (geoRule) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// typed is a stage whose type name (generic) is not a valid id.
type typed[T any] struct{}

func (typed[T]) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// impostor is an app's stage claiming the IP rule's id.
type impostor struct{ geoRule }

func (impostor) Describe() inspection.StageDescription {
	return inspection.StageDescription{ID: pipeline.IDIP, Name: "Not the IP rule"}
}

// twin and otherTwin are two types of one id.
type twin struct{ geoRule }

func (twin) Describe() inspection.StageDescription {
	return inspection.StageDescription{ID: "twin", Name: "Twin"}
}

type otherTwin struct{ geoRule }

func (otherTwin) Describe() inspection.StageDescription {
	return inspection.StageDescription{ID: "twin", Name: "Other twin"}
}

// denying denies every request for reason.
type denying struct{ reason enums.Reason }

func (d denying) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return inspection.Deny(d.reason, "", nil, nil), nil
}

// store is the settings store of a catalog, with its loader.
type store struct {
	repo   *storage.InMemorySettingsRepository
	loader *settings.Loader
}

func newStore(defaults map[string]any) *store {
	repo := storage.NewInMemorySettingsRepository()
	return &store{repo: repo, loader: settings.NewLoader(repo, defaults, settings.DefaultSchema())}
}

func (s *store) put(t *testing.T, values map[string]any) {
	t.Helper()
	if err := s.repo.Put(context.Background(), values); err != nil {
		t.Fatal(err)
	}
}

func (s *store) load(t *testing.T) *settings.Settings {
	t.Helper()
	in, err := s.loader.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// loose returns settings of no schema: what the static configuration
// holds, typed as it is.
func loose(t *testing.T, values map[string]any) *settings.Settings {
	t.Helper()
	s, err := settings.Resolve(settings.Nest(values), nil, settings.NewSchema(nil, nil), "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func visitor(t *testing.T, ip, path string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: ip, Path: path, UserAgent: "Mozilla/5.0", Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func catalog(t *testing.T, cfg pipeline.Config) *pipeline.Catalog {
	t.Helper()
	c, err := pipeline.NewCatalog(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheCatalogRefusesWhatDoesNotFit(t *testing.T) {
	loader := newStore(nil).loader
	build := func(context.Context, pipeline.Build) (inspection.Stage, error) { return geoRule{}, nil }
	for _, c := range []struct {
		name string
		cfg  pipeline.Config
		msg  string
	}{
		{"no settings", pipeline.Config{}, "The catalog needs the settings"},
		{"an unknown override", pipeline.Config{Settings: loader, Overrides: map[string]pipeline.Factory{"geo": build}}, `Overrides: "geo"`},
		{"a nil override", pipeline.Config{Settings: loader, Overrides: map[string]pipeline.Factory{pipeline.IDIP: nil}}, `Overrides: "ip"`},
		{"an unknown built-in", pipeline.Config{Settings: loader, Stages: []pipeline.Spec{pipeline.Builtin("geo")}}, `Stages[0]: "geo" is not a built-in stage.`},
		{"an empty spec", pipeline.Config{Settings: loader, Stages: []pipeline.Spec{{}}}, "Stages[0]: A stage needs a stage"},
		{"a lazy stage without a factory", pipeline.Config{Settings: loader, Stages: []pipeline.Spec{pipeline.Lazy(geoRule{}, nil)}}, "Stages[0]: A stage needs"},
		{"no id", pipeline.Config{Settings: loader, Stages: []pipeline.Spec{pipeline.Instance(typed[int]{})}}, `Stages[0]: "`},
		{"a built-in's id", pipeline.Config{Settings: loader, Stages: []pipeline.Spec{pipeline.Instance(impostor{})}}, `both describe themselves as "ip"`},
		{"one id, two types", pipeline.Config{Settings: loader, Stages: []pipeline.Spec{pipeline.Instance(twin{}), pipeline.Instance(otherTwin{})}},
			`Stages[1]: github.com/terrylinooo/shieldon.go/pipeline_test.otherTwin and github.com/terrylinooo/shieldon.go/pipeline_test.twin both describe themselves as "twin"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := pipeline.NewCatalog(c.cfg)
			if !errors.Is(err, pipeline.ErrInvalidArgument) && !errors.Is(err, inspection.ErrInvalidArgument) || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// The catalog is PHP's PipelineCatalog: the configured stages in their
// order and on, the other built-ins off, the components off before the
// first filter, and what is stored over them.
func TestTheCatalogsLayout(t *testing.T) {
	ctx := context.Background()
	st := newStore(nil)
	c := catalog(t, pipeline.Config{
		Settings: st.loader,
		Stages: []pipeline.Spec{
			pipeline.Builtin(pipeline.IDIP), pipeline.Instance(geoRule{}), pipeline.Instance(geoRule{}), pipeline.Builtin(pipeline.IDFrequency),
		},
	})
	geo := inspection.TypeName(geoRule{})
	added, err := c.Components().Add(ctx, unstored(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(c.Configured()); !slices.Equal(got, []string{pipeline.IDIP, geo, pipeline.IDFrequency}) {
		t.Fatalf("configured %q", got)
	}
	layout, broken, err := c.Current(ctx, st.load(t))
	if err != nil || len(broken) != 0 {
		t.Fatal(err)
	}
	if on := ids(layout.Enabled()); !slices.Equal(on, []string{pipeline.IDIP, geo, pipeline.IDFrequency}) {
		t.Fatalf("on %q", on)
	}
	stage, _ := added.StageID()
	if i, j := slices.Index(layout.IDs(), stage), slices.Index(layout.IDs(), pipeline.IDFrequency); i < 0 || i+1 != j {
		t.Fatalf("order %q", layout.IDs())
	}
	if e, _ := layout.Find(geo); e.Source != enums.StageSourceApp || e.TypeName != geo {
		t.Fatalf("%+v", e)
	}
	// The firewall reads only the components switched on.
	running, err := c.Running(ctx, st.load(t))
	if err != nil || slices.Contains(running.IDs(), stage) {
		t.Fatalf("%v, %v", running.IDs(), err)
	}
	st.put(t, map[string]any{
		pipeline.SettingEnabled: []string{stage, "component:9", "component:x"}, pipeline.SettingDisabled: []string{pipeline.IDIP, "component:9"},
		pipeline.SettingOrder: []string{},
	})
	in := st.load(t)
	if got := pipeline.ComponentsOn(in); !slices.Equal(got, []int64{added.ID()}) {
		t.Fatalf("on %v", got)
	}
	running, err = c.Running(ctx, in)
	if err != nil || !running.IsEnabled(stage) || running.IsEnabled(pipeline.IDIP) || !running.Stored() {
		t.Fatalf("%v, %v", running.IDs(), err)
	}
	if id, ok := c.StageOf("rules.ip.allow"); !ok || id != pipeline.IDIP {
		t.Fatal(id)
	}
	if _, ok := c.StageOf("logs.retention_days"); ok {
		t.Fatal("a stage of the logs")
	}
	if s, err := c.Settings(ctx); err != nil || !s.IsStored(pipeline.SettingOrder) {
		t.Fatal(err)
	}
	// A component not stored yet has no stage id.
	if _, err := c.Layout(in, []*components.Component{unstored(t)}); !errors.Is(err, components.ErrNoStageID) {
		t.Fatal(err)
	}
}

// unstored is a component denying /admin, not stored yet.
func unstored(t *testing.T) *components.Component {
	t.Helper()
	condition, _ := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
	c, err := components.NewComponent("Block admin", "", enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// failing is a component store whose method named fails.
type failing struct {
	components.Repository
	fail string
}

var errBroken = errors.New("broken")

func (f failing) Survey(ctx context.Context) ([]*components.Component, map[int64]string, error) {
	if f.fail == "Survey" {
		return nil, nil, errBroken
	}
	return f.Repository.Survey(ctx)
}

func (f failing) Only(ctx context.Context, ids []int64) ([]*components.Component, error) {
	if f.fail == "Only" {
		return nil, errBroken
	}
	return f.Repository.Only(ctx, ids)
}

// brokenSettings cannot be read.
type brokenSettings struct{}

func (brokenSettings) Load(context.Context) (*settings.Settings, error) { return nil, errBroken }

func TestTheCatalogsStoresFailing(t *testing.T) {
	ctx := context.Background()
	st := newStore(nil)
	st.put(t, map[string]any{pipeline.SettingEnabled: []string{"component:1"}})
	survey := catalog(t, pipeline.Config{Settings: st.loader, Components: failing{storage.NewInMemoryComponentRepository(), "Survey"}})
	if _, _, err := survey.Current(ctx, st.load(t)); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
	only := catalog(t, pipeline.Config{Settings: st.loader, Components: failing{storage.NewInMemoryComponentRepository(), "Only"}})
	if _, err := only.Running(ctx, st.load(t)); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
	if _, err := only.ResolveStages(ctx); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
	if _, err := catalog(t, pipeline.Config{Settings: brokenSettings{}}).InForce(ctx); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
	// A static value JSON cannot hold cannot be stamped.
	odd := catalog(t, pipeline.Config{Settings: settings.NewLoader(storage.NewInMemorySettingsRepository(), map[string]any{"app.hook": func() {}}, settings.DefaultSchema())})
	if _, err := odd.ResolveStages(ctx); err == nil || !strings.Contains(err.Error(), "cannot be stamped") {
		t.Fatal(err)
	}
}

// The firewall's stages: built only while switched on, once a version,
// and again when a setting or a component switched on changes.
func TestTheCatalogResolvesTheStagesInForce(t *testing.T) {
	ctx := context.Background()
	st := newStore(map[string]any{"rules.ip.deny": []string{"203.0.113.0/24"}})
	var mu sync.Mutex
	builds := map[string]int{}
	counted := func(id string, stage inspection.Stage) pipeline.Factory {
		return func(context.Context, pipeline.Build) (inspection.Stage, error) {
			mu.Lock()
			defer mu.Unlock()
			builds[id]++
			return stage, nil
		}
	}
	c := catalog(t, pipeline.Config{
		Settings: st.loader,
		Stages: []pipeline.Spec{
			pipeline.Builtin(pipeline.IDIP),
			pipeline.Lazy(geoRule{}, counted("geo", denying{enums.ReasonManualBan})),
		},
		Overrides: map[string]pipeline.Factory{pipeline.IDRDNS: counted(pipeline.IDRDNS, geoRule{})},
	})
	p := c.Pipeline()
	if !p.Resolved() || len(p.Stages()) != 0 {
		t.Fatal("a resolved pipeline")
	}
	// The IP rule decides first.
	if v, err := p.Inspect(ctx, visitor(t, "203.0.113.9", "/")); err != nil || v.Reason() != enums.ReasonIPDenied {
		t.Fatalf("%v, %v", v, err)
	}
	if v, _ := p.Inspect(ctx, visitor(t, "198.51.100.9", "/")); v.Reason() != enums.ReasonManualBan {
		t.Fatalf("%v", v)
	}
	if builds["geo"] != 1 || builds[pipeline.IDRDNS] != 0 {
		t.Fatalf("builds %v", builds)
	}
	// Moved before the IP rule: the app's stage decides.
	geo := inspection.TypeName(geoRule{})
	st.put(t, map[string]any{pipeline.SettingOrder: []string{geo, pipeline.IDIP}})
	if v, _ := p.Inspect(ctx, visitor(t, "203.0.113.9", "/")); v.Reason() != enums.ReasonManualBan {
		t.Fatalf("%v", v)
	}
	// Switched off: not built again, the request passes.
	st.put(t, map[string]any{pipeline.SettingDisabled: []string{geo, pipeline.IDIP}})
	if v, _ := p.Inspect(ctx, visitor(t, "203.0.113.9", "/")); !v.Undecided() {
		t.Fatalf("%v", v)
	}
	if err := p.Reset(ctx, visitor(t, "203.0.113.9", "/")); err != nil {
		t.Fatal(err)
	}
	if builds["geo"] != 2 {
		t.Fatalf("builds %v", builds)
	}
	// A component switched on decides; the DNS rule switched on is the
	// override's.
	added, _ := c.Components().Add(ctx, unstored(t))
	stage, _ := added.StageID()
	st.put(t, map[string]any{pipeline.SettingEnabled: []string{stage, pipeline.IDRDNS}})
	if v, _ := p.Inspect(ctx, visitor(t, "198.51.100.9", "/admin")); v.Reason() != enums.ReasonCustomRule {
		t.Fatalf("%v", v)
	}
	layout, err := c.InForce(ctx)
	if err != nil || !layout.IsEnabled(stage) || !layout.IsEnabled(pipeline.IDRDNS) || builds[pipeline.IDRDNS] != 1 {
		t.Fatalf("%v, %v, %v", layout, err, builds)
	}
	// The component changed: built again.
	if _, err := c.Components().Update(ctx, component(t, added.ID(), enums.ComponentActionAllow, "Let admin in")); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Inspect(ctx, visitor(t, "198.51.100.9", "/admin")); v.Action() != enums.ActionAllow {
		t.Fatalf("%v", v)
	}
	if builds[pipeline.IDRDNS] != 2 {
		t.Fatalf("builds %v", builds)
	}
}

// unresettable fails to reset.
type unresettable struct{ geoRule }

func (unresettable) Reset(context.Context, *inspection.Visitor) error { return errBroken }

func TestTheStagesThatCannotBeBuilt(t *testing.T) {
	ctx := context.Background()
	st := newStore(nil)
	for _, c := range []struct {
		name    string
		factory pipeline.Factory
		want    error
	}{
		{"an error", func(context.Context, pipeline.Build) (inspection.Stage, error) { return nil, errBroken }, errBroken},
		{"no stage", func(context.Context, pipeline.Build) (inspection.Stage, error) { return nil, nil }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			cat := catalog(t, pipeline.Config{Settings: st.loader, Stages: []pipeline.Spec{pipeline.Lazy(geoRule{}, c.factory)}})
			_, err := cat.Pipeline().Inspect(ctx, visitor(t, "198.51.100.9", "/"))
			var stageErr *pipeline.StageError
			if !errors.As(err, &stageErr) || stageErr.ID != inspection.TypeName(geoRule{}) || (c.want != nil && !errors.Is(err, c.want)) ||
				!strings.HasPrefix(err.Error(), "pipeline: stage ") {
				t.Fatalf("got %v", err)
			}
			if err := cat.Pipeline().Reset(ctx, visitor(t, "198.51.100.9", "/")); err == nil {
				t.Fatal("no error")
			}
		})
	}
	// A stage the catalog does not have, in a layout of its own.
	cat := catalog(t, pipeline.Config{Settings: st.loader})
	other, _ := pipeline.Arrange([]pipeline.Entry{entry(geoRule{})}, nil, nil, pipeline.Stored{})
	if _, err := cat.Builder(ctx, st.load(t), other)(other.Entries()[0]); err == nil || !strings.Contains(err.Error(), "no such stage") {
		t.Fatal(err)
	}
	// A stage that fails to reset stops the reset.
	resets := catalog(t, pipeline.Config{Settings: st.loader, Stages: []pipeline.Spec{pipeline.Instance(unresettable{})}})
	if err := resets.Pipeline().Reset(ctx, visitor(t, "198.51.100.9", "/")); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
}

// Every built-in stage builds from the settings, as PHP's StageFactory.
func TestTheBuiltinStagesBuildFromTheSettings(t *testing.T) {
	ctx := context.Background()
	frozen := clock.NewFrozenAt(1_700_000_000)
	routes, _ := probes.NewStaticAppRoutes([]string{"/.env"})
	cfg := pipeline.Config{
		Rules: storage.NewInMemoryRuleRepository(frozen), Counters: storage.NewInMemoryCounterStore(frozen), Clock: frozen,
		Traps: honeypot.NewTrapFile(t.TempDir() + "/traps.json"), Routes: routes,
		HeaderDeny: []checks.HeaderFragments{{Name: "x-scanner", Fragments: []string{"yes"}}},
	}
	all := map[string]any{
		"bans.escalation.enabled": true, "honeypot.ban_seconds": 0, "probes.ban_seconds": 60,
		"filters.frequency.per_second": 5, "probes.enabled_groups": []string{"php_files"}, "probes.disabled_groups": []string{"wordpress"},
	}
	cfg.Settings = settings.NewLoader(storage.NewInMemorySettingsRepository(), all, settings.DefaultSchema())
	var every []pipeline.Spec
	for _, stage := range pipeline.BuiltinStages() {
		every = append(every, pipeline.Builtin(stage.Describe().ID))
	}
	cfg.Stages = every
	c := catalog(t, cfg)
	stages, err := c.ResolveStages(ctx)
	if err != nil || len(stages) != len(pipeline.BuiltinStages()) {
		t.Fatalf("%d, %v", len(stages), err)
	}
	for i, stage := range stages {
		if got, want := inspection.TypeName(stage), inspection.TypeName(pipeline.BuiltinStages()[i]); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
	// The probes as the settings switch them: the groups switched off are
	// off, and the app's route wins.
	in, _ := cfg.Settings.Load(ctx)
	catalogue, err := c.ProbeCatalogue(in)
	if err != nil || catalogue.IsProbe("/wp-json/") || !catalogue.IsProbe("/.env") {
		t.Fatal(err)
	}
	if c.Routes() != routes || len(c.ProbeGroups()) != len(probes.DefaultGroups()) {
		t.Fatal("the probes' configuration")
	}
	if off := pipeline.OffProbeGroups(in); !slices.Equal(off, []string{"wordpress"}) {
		t.Fatalf("off %q", off)
	}
	groups := []probes.ProbeGroup{{Name: "mine", Patterns: []string{"/secret"}}}
	mine := catalog(t, pipeline.Config{Settings: cfg.Settings, ProbeGroups: groups})
	if got := mine.ProbeGroups(); len(got) != 1 || got[0].Name != "mine" {
		t.Fatalf("%v", got)
	}
	// The honeypot and the probes spare the crawlers while the trusted
	// crawlers' stage runs first: the catalog's own, or the defaults.
	bots := []checks.TrustedBot{checks.DefaultTrustedBots()[0]}
	for _, given := range [][]checks.TrustedBot{nil, bots} {
		cfg.TrustedBots = given
		withBots := catalog(t, cfg)
		layout, err := withBots.InForce(ctx)
		if err != nil || !(pipeline.Build{Settings: in, Layout: layout}).RunsBefore(pipeline.IDTrustedBots, pipeline.IDHoneypot) {
			t.Fatalf("the order: %v", err)
		}
	}
	// No impostors denied: no crawler spared.
	noImpostors := map[string]any{"rules.trusted_bots.deny_impostors": false}
	cfg.Settings = settings.NewLoader(storage.NewInMemorySettingsRepository(), noImpostors, settings.DefaultSchema())
	if _, err := catalog(t, cfg).ResolveStages(ctx); err != nil {
		t.Fatal(err)
	}
	// A resolver of the app's, then the defaults: the system's clock and
	// resolver.
	cfg.Resolver = dns.NewSystemResolver()
	if _, err := catalog(t, cfg).ResolveStages(ctx); err != nil {
		t.Fatal(err)
	}
	cfg.Clock, cfg.Resolver = nil, nil
	if _, err := catalog(t, cfg).ResolveStages(ctx); err != nil {
		t.Fatal(err)
	}
	// A honeypot without its traps denies nothing.
	bare := catalog(t, pipeline.Config{Settings: newStore(nil).loader, Stages: []pipeline.Spec{pipeline.Builtin(pipeline.IDHoneypot)}})
	if v, err := bare.Pipeline().Inspect(ctx, visitor(t, "198.51.100.9", "/")); err != nil || !v.Undecided() {
		t.Fatalf("%v, %v", v, err)
	}
}

func TestRunsBefore(t *testing.T) {
	off, _ := pipeline.Arrange(nil, builtins(), nil, pipeline.Stored{})
	on, _ := off.Rearranged(off.IDs(), nil)
	b := func(l *pipeline.Layout) pipeline.Build { return pipeline.Build{Layout: l} }
	if b(off).RunsBefore(pipeline.IDTrustedBots, pipeline.IDProbes) || b(on).RunsBefore(pipeline.IDProbes, pipeline.IDHoneypot) ||
		!b(on).RunsBefore(pipeline.IDTrustedBots, pipeline.IDProbes) || b(on).RunsBefore(pipeline.IDTrustedBots, "gone") {
		t.Fatal("the order")
	}
}

func builtins() []pipeline.Entry {
	var out []pipeline.Entry
	for _, stage := range pipeline.BuiltinStages() {
		out = append(out, entry(stage))
	}
	return out
}

// A built-in stage that cannot be built: a store not given, an option of
// the wrong type, a value its constructor refuses.
func TestTheBuiltinStagesThatCannotBeBuilt(t *testing.T) {
	ctx := context.Background()
	frozen := clock.NewFrozenAt(1_700_000_000)
	stores := pipeline.Config{Rules: storage.NewInMemoryRuleRepository(frozen), Counters: storage.NewInMemoryCounterStore(frozen), Clock: frozen}
	for _, c := range []struct {
		id      string
		values  map[string]any
		noStore bool
		msg     string
	}{
		{pipeline.IDRuleList, nil, true, "it needs Rules"},
		{pipeline.IDTrustedBots, nil, true, "it needs Counters"},
		{pipeline.IDFrequency, nil, true, "it needs Counters"},
		{pipeline.IDIP, map[string]any{"rules.ip.allow": 7}, false, "rules.ip.allow"},
		{pipeline.IDIP, map[string]any{"rules.ip.deny_all": "yes"}, false, "rules.ip.deny_all"},
		{pipeline.IDIP, map[string]any{"rules.ip.deny": []string{"not an address"}}, false, "not an address"},
		{pipeline.IDRuleList, map[string]any{"bans.escalation.enabled": true, "bans.escalation.attempts": 0}, false, "attempts"},
		{pipeline.IDFrequency, map[string]any{"filters.frequency.per_second": "5"}, false, "per_second"},
		{pipeline.IDCookie, map[string]any{"filters.cookie.limit": "5"}, false, "limit"},
		{pipeline.IDProbes, map[string]any{"probes.patterns": []string{"/a/***"}}, false, ""},
		{pipeline.IDProbes, map[string]any{"probes.exceptions": 7}, false, "probes.exceptions"},
	} {
		t.Run(c.id+" "+c.msg, func(t *testing.T) {
			cfg := stores
			if c.noStore {
				cfg = pipeline.Config{}
			}
			cfg.Settings = newStore(nil).loader
			cat := catalog(t, cfg)
			layout, _ := pipeline.Arrange(nil, builtins(), nil, pipeline.Stored{})
			entry, _ := layout.Find(c.id)
			_, err := cat.Builder(ctx, loose(t, c.values), layout)(entry)
			if err == nil || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("got %v", err)
			}
			var missing *pipeline.MissingStoreError
			if c.noStore != errors.As(err, &missing) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// Nothing configured: every stage off, nothing built.
	empty := catalog(t, pipeline.Config{Settings: newStore(nil).loader, Stages: []pipeline.Spec{}})
	if stages, err := empty.ResolveStages(ctx); err != nil || len(stages) != 0 {
		t.Fatalf("%v, %v", stages, err)
	}
}

func TestTheDefaultStages(t *testing.T) {
	var got []string
	for _, spec := range pipeline.DefaultStages() {
		c := catalog(t, pipeline.Config{Settings: newStore(nil).loader, Stages: []pipeline.Spec{spec}})
		got = append(got, c.Configured()[0].ID())
	}
	want := []string{"ip", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "frequency"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	// A Lazy of a built-in type replaces how Shieldon builds it.
	replaced := pipeline.Lazy((*checks.IPRule)(nil), func(context.Context, pipeline.Build) (inspection.Stage, error) {
		return denying{enums.ReasonManualBan}, nil
	})
	c := catalog(t, pipeline.Config{Settings: newStore(nil).loader, Stages: []pipeline.Spec{replaced, pipeline.Builtin(pipeline.IDIP)}})
	if e := c.Configured(); len(e) != 1 || e[0].Source != enums.StageSourceBuiltin {
		t.Fatalf("%+v", e)
	}
	if v, err := c.Pipeline().Inspect(context.Background(), visitor(t, "198.51.100.9", "/")); err != nil || v.Reason() != enums.ReasonManualBan {
		t.Fatalf("%v, %v", v, err)
	}
}

// The trusted crawlers' limits are the app's when given: limits that do
// not fit fail the stage, those that do build it.
func TestTheTrustedBotLimits(t *testing.T) {
	ctx := context.Background()
	frozen := clock.NewFrozenAt(1_700_000_000)
	layout, _ := pipeline.Arrange(nil, builtins(), nil, pipeline.Stored{})
	entry, _ := layout.Find(pipeline.IDTrustedBots)
	for _, c := range []struct {
		perClient int
		fails     bool
	}{{0, true}, {3, false}} {
		limits := checks.DefaultTrustedBotConfig()
		limits.LookupsPerClient = c.perClient
		cat := catalog(t, pipeline.Config{Settings: newStore(nil).loader, Counters: storage.NewInMemoryCounterStore(frozen), Clock: frozen, TrustedBotLimits: &limits})
		_, err := cat.Builder(ctx, loose(t, nil), layout)(entry)
		if (err != nil) != c.fails || (c.fails && !strings.Contains(err.Error(), "lookup limits")) {
			t.Fatalf("%d: %v", c.perClient, err)
		}
	}
}

// The catalog's stores, as the panel checks them.
func TestTheCatalogsStores(t *testing.T) {
	st := newStore(nil)
	ruleStore := storage.NewInMemoryRuleRepository(clock.NewFrozenAt(1))
	c := catalog(t, pipeline.Config{Settings: st.loader, Rules: ruleStore})
	if c.Loader() != st.loader || c.Rules() != ruleStore || c.Loader().Store() != st.repo {
		t.Fatal("not the catalog's stores")
	}
	if catalog(t, pipeline.Config{Settings: brokenSettings{}}).Loader() != nil {
		t.Fatal("a loader of another source")
	}
}

// A change undone, or a request that read the settings just before a
// change, finds the stages built before it: nothing is built again.
func TestAVersionBuiltBeforeIsNotBuiltAgain(t *testing.T) {
	ctx := context.Background()
	st := newStore(nil)
	var builds atomic.Int32
	c := catalog(t, pipeline.Config{Settings: st.loader, Stages: []pipeline.Spec{
		pipeline.Builtin(pipeline.IDIP),
		pipeline.Lazy(geoRule{}, func(context.Context, pipeline.Build) (inspection.Stage, error) {
			builds.Add(1)
			return geoRule{}, nil
		}),
	}})
	resolve := func(want int32) {
		t.Helper()
		if _, err := c.ResolveStages(ctx); err != nil || builds.Load() != want {
			t.Fatalf("%v, built %d times, want %d", err, builds.Load(), want)
		}
	}
	resolve(1)
	resolve(1)
	st.put(t, map[string]any{"rules.ip.deny": []string{"192.0.2.0/24"}})
	resolve(2)
	// Undone, and done again: both versions were built.
	if err := st.repo.Forget(ctx, "rules.ip.deny"); err != nil {
		t.Fatal(err)
	}
	resolve(2)
	st.put(t, map[string]any{"rules.ip.deny": []string{"192.0.2.0/24"}})
	resolve(2)
	layout, err := c.InForce(ctx)
	if err != nil || !layout.IsEnabled(pipeline.IDIP) {
		t.Fatalf("%v", err)
	}
	// A third version: the oldest is gone, built again when it comes back.
	st.put(t, map[string]any{"rules.ip.deny": []string{"192.0.2.0/25"}})
	resolve(3)
	if err := st.repo.Forget(ctx, "rules.ip.deny"); err != nil {
		t.Fatal(err)
	}
	resolve(4)
}
