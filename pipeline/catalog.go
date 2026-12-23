package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/probes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// Factory builds a stage from the settings in force. A stage that is
// switched off is never built, so its factory is never called.
type Factory func(ctx context.Context, b Build) (inspection.Stage, error)

// Build is what a Factory builds a stage from: the settings in force and
// the layout the stage runs in.
type Build struct {
	Settings *settings.Settings
	Layout   *Layout
}

// RunsBefore reports whether the stage first is switched on and comes
// before the stage id in the layout (PHP crawlersCheckedBefore: the
// honeypot and the probes spare a crawler a long ban only while the
// trusted crawlers' stage checks it first).
func (b Build) RunsBefore(first, id string) bool {
	firstAt, ok := b.Layout.index[first]
	idAt, found := b.Layout.index[id]
	return ok && found && b.Layout.IsEnabled(first) && firstAt < idAt
}

// Spec is one stage of the app's configuration: what it is and how it is
// built. Make one with Builtin, Instance or Lazy.
type Spec struct {
	builtin   string
	described inspection.Stage
	stage     inspection.Stage
	factory   Factory
}

// Builtin is Shieldon's own stage of an id (IDIP, "user_agent", ...: the
// ids of BuiltinStages), built by the catalog from the settings in force
// and Config's stores, as the PHP package builds it from its container.
func Builtin(id string) Spec { return Spec{builtin: id} }

// Instance is a stage the app built: it runs as it is while switched on.
func Instance(stage inspection.Stage) Spec { return Spec{described: stage, stage: stage} }

// Lazy is a stage built by factory only while it is switched on (again
// whenever the settings or the components change). described says what
// the stage is without building it: a nil pointer of its type, whose
// Describe reads no receiver ((*GeoRule)(nil)), as the built-in stages
// are described. A Lazy of a built-in type ((*checks.IPRule)(nil))
// replaces how Shieldon builds that stage. The Rule components page's dry
// run (trialPipeline, through Builder) calls factory too, for each trial
// that reaches the stage, so that the trial runs the stage as the
// firewall would build it: a factory must not act on the world.
func Lazy(described inspection.Stage, factory Factory) Spec {
	return Spec{described: described, factory: factory}
}

// DefaultStages are the stages the PHP package's config/shieldon.php
// configures, in its order: the IP rule, the rule list, the trusted
// crawlers, the honeypot, the scanner probes, the user agent and header
// rules, and the frequency filter. The others (the DNS rule, the cookie,
// referer and session filters) are offered on the Rule components page,
// switched off.
func DefaultStages() []Spec {
	ids := []string{IDIP, IDRuleList, IDTrustedBots, IDHoneypot, IDProbes, IDUserAgent, IDHeader, IDFrequency}
	specs := make([]Spec, len(ids))
	for i, id := range ids {
		specs[i] = Builtin(id)
	}
	return specs
}

// SettingsSource reads the settings in force: a *settings.Loader.
type SettingsSource interface {
	Load(ctx context.Context) (*settings.Settings, error)
}

// Config is what a Catalog is made of. Only Settings is required.
type Config struct {
	// Stages are the app's stages in their default order, switched on: the
	// configuration's (PHP shieldon.stages). Every built-in stage they
	// leave out is offered switched off.
	Stages []Spec
	// Overrides build built-in stages, by id, instead of Shieldon, whether
	// Stages configures them or not.
	Overrides map[string]Factory
	// Components keeps the components built in the panel. nil: an empty
	// store in memory.
	Components components.Repository
	// Settings reads the settings in force on every request: the stored
	// order and switches (SettingOrder, SettingEnabled, SettingDisabled)
	// and the built-in stages' options.
	Settings SettingsSource

	// What the built-in stages need. Rules is the rule list's store;
	// Counters keep the filters' and the trusted crawlers' counts; Clock
	// is their time (nil: clock.System); Resolver the DNS lookups of the
	// trusted crawlers and the DNS rule (nil: dns.NewSystemResolver()). A
	// stage switched on without the store it needs fails to build, and
	// the request with it.
	Rules    rules.RuleRepository
	Counters contracts.CounterStore
	Clock    contracts.Clock
	Resolver contracts.HostnameResolver
	// Traps are the honeypot's traps (a *honeypot.TrapFile). nil: none,
	// so the honeypot denies nothing.
	Traps checks.TrapSource
	// Routes are the app's routes, which win over a probe pattern. nil:
	// none known.
	Routes probes.AppRoutes
	// ProbeGroups are the scanner probes' groups before the settings
	// switch them off. nil: probes.DefaultGroups().
	ProbeGroups []probes.ProbeGroup
	// TrustedBots are the crawlers the trusted crawlers' stage verifies,
	// and the honeypot and the probes spare a long ban. nil:
	// checks.DefaultTrustedBots().
	TrustedBots []checks.TrustedBot
	// TrustedBotLimits are the trusted crawlers' stage's DNS lookups a
	// minute and how long it remembers an outcome (PHP
	// rules.trusted_bots.lookups_per_client, lookups_total,
	// remember_verified, remember_impostors). nil:
	// checks.DefaultTrustedBotConfig()'s. Its Bots, DenyImpostors and
	// IPv6Prefix are not read: TrustedBots, and the settings'
	// rules.trusted_bots.deny_impostors and ipv6 prefix, give them.
	TrustedBotLimits *checks.TrustedBotConfig
	// HeaderDeny is the header rule's deny list (checks.NewHeaderRule's).
	HeaderDeny []checks.HeaderFragments
}

// Catalog (PHP PipelineCatalog, with the Laravel provider's
// InspectionPipeline) is every stage the pipeline can run and how each is
// built: the app's stages (Config.Stages) in their default order and
// switched on, Shieldon's own stages they leave out, switched off, and the
// components built in the panel, switched off; the order and switches
// stored at run time go over them (Layout).
//
// The firewall runs its Pipeline, which reads the stored layout for each
// request and builds the stages switched on, again only when the settings
// or the components switched on change: a switch flipped on the Rule
// components page, by any process sharing the stores, is in force from the
// next request on, with no restart. The panel reads the same catalog, so
// its pages show what the firewall runs.
//
// A Catalog is safe for concurrent use when its stores and factories are.
type Catalog struct {
	cfg        Config
	configured []Entry
	builtins   []Entry
	factories  map[string]Factory
	// running are the stages in force, read without a lock while the
	// version holds; previous the ones in force before them, which a
	// request that read the settings just before a change (or after a
	// change undone) gets back with no build. mu is held
	// only while the stages of a new version are built, so requests
	// meeting the same new version at once build it once.
	running  atomic.Pointer[runningStages]
	mu       sync.Mutex
	previous *runningStages
}

// runningStages are the stages built for one version of the settings and
// components.
type runningStages struct {
	version string
	layout  *Layout
	stages  []inspection.Stage
}

// NewCatalog returns the catalog of cfg. It returns an error wrapping
// ErrInvalidArgument when cfg.Settings is nil, a Spec is empty or names a
// built-in stage there is not, two stages of different types share an id,
// a stage's description does not fit, or an override names no built-in
// stage.
func NewCatalog(cfg Config) (*Catalog, error) {
	if cfg.Settings == nil {
		return nil, invalid("The catalog needs the settings (pipeline.Config.Settings).")
	}
	if cfg.Components == nil {
		cfg.Components = storage.NewInMemoryComponentRepository()
	}
	c := &Catalog{cfg: cfg, factories: map[string]Factory{}}
	byType := map[string]string{}
	for _, stage := range BuiltinStages() {
		entry := Entry{Stage: stage.Describe(), Source: enums.StageSourceBuiltin, TypeName: inspection.TypeName(stage)}
		c.builtins = append(c.builtins, entry)
		c.factories[entry.ID()] = c.builtin(entry.ID())
		byType[entry.ID()] = entry.TypeName
	}
	for id, factory := range cfg.Overrides {
		if _, ok := byType[id]; !ok || factory == nil {
			return nil, invalid(`Overrides: "%s" is not a built-in stage, or its factory is nil.`, id)
		}
		c.factories[id] = factory
	}
	seen := map[string]bool{}
	for i, spec := range cfg.Stages {
		entry, factory, err := c.entry(spec)
		if err != nil {
			return nil, fmt.Errorf("Stages[%d]: %w", i, err)
		}
		id := entry.ID()
		if other, ok := byType[id]; ok && other != entry.TypeName {
			return nil, invalid(`Stages[%d]: %s and %s both describe themselves as "%s"; give each its own id.`, i, entry.TypeName, other, id)
		}
		if seen[id] {
			continue // listed twice: it runs once
		}
		seen[id], byType[id] = true, entry.TypeName
		c.configured = append(c.configured, entry)
		if factory != nil {
			c.factories[id] = factory
		}
	}
	return c, nil
}

// entry describes a spec, with its factory (nil for a built-in Shieldon
// builds).
func (c *Catalog) entry(spec Spec) (Entry, Factory, error) {
	if spec.builtin != "" {
		for _, entry := range c.builtins {
			if entry.ID() == spec.builtin {
				return entry, nil, nil
			}
		}
		return Entry{}, nil, invalid(`"%s" is not a built-in stage.`, spec.builtin)
	}
	if spec.described == nil || (spec.stage == nil && spec.factory == nil) {
		return Entry{}, nil, invalid("A stage needs a stage (Instance) or a description and a factory (Lazy).")
	}
	stage, err := inspection.NewStageDescription(inspection.Describe(spec.described))
	if err != nil {
		return Entry{}, nil, err
	}
	name := inspection.TypeName(spec.described)
	source := enums.StageSourceApp
	if IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	factory := spec.factory
	if spec.stage != nil {
		built := spec.stage
		factory = func(context.Context, Build) (inspection.Stage, error) { return built, nil }
	}
	return Entry{Stage: stage, Source: source, TypeName: name}, factory, nil
}

// Loader returns the *settings.Loader the catalog reads its settings
// from, nil when Config.Settings is another SettingsSource.
func (c *Catalog) Loader() *settings.Loader {
	loader, _ := c.cfg.Settings.(*settings.Loader)
	return loader
}

// Rules returns the rule list's store (Config.Rules), nil when none is
// given.
func (c *Catalog) Rules() rules.RuleRepository { return c.cfg.Rules }

// Components returns the store of the components built in the panel.
func (c *Catalog) Components() components.Repository { return c.cfg.Components }

// Settings returns the settings in force, read from Config.Settings.
func (c *Catalog) Settings(ctx context.Context) (*settings.Settings, error) {
	return c.cfg.Settings.Load(ctx)
}

// Configured returns the app's stages, in their default order.
func (c *Catalog) Configured() []Entry { return slices.Clone(c.configured) }

// Layout returns the layout in force under s with the components given
// (PHP PipelineCatalog::layout): every stored one that fits to show them
// all, those switched on to run them, or a change before it is stored.
// It returns an error wrapping components.ErrNoStageID for a component
// not stored yet.
func (c *Catalog) Layout(s *settings.Settings, built []*components.Component) (*Layout, error) {
	var panel []Entry
	for _, component := range built {
		described, err := component.Describe()
		if err != nil {
			return nil, err
		}
		panel = append(panel, Entry{Stage: described, Source: enums.StageSourcePanel, Component: component})
	}
	stored := Stored{}
	if s.IsStored(SettingOrder) {
		stored.Order, _ = s.Strings(SettingOrder)
	}
	stored.Enabled, _ = s.Strings(SettingEnabled)
	stored.Disabled, _ = s.Strings(SettingDisabled)
	// Every description was checked by NewCatalog or comes from a stored
	// component, so Arrange cannot fail.
	layout, _ := Arrange(c.configured, c.builtins, panel, stored)
	return layout, nil
}

// Current returns the layout under s with every stored component that
// fits, and why each other one is left out, by id (PHP
// PipelineChanges::current): what the panel shows.
func (c *Catalog) Current(ctx context.Context, s *settings.Settings) (*Layout, map[int64]string, error) {
	fit, broken, err := c.cfg.Components.Survey(ctx)
	if err != nil {
		return nil, nil, err
	}
	layout, err := c.Layout(s, fit)
	return layout, broken, err
}

// Running returns the layout the firewall runs under s (PHP
// PipelineCatalog::running): the same stages switched on as Current, but
// only the components switched on are read. It returns the store's
// error, an *components.InvalidComponentError among them for a component
// switched on that does not fit.
func (c *Catalog) Running(ctx context.Context, s *settings.Settings) (*Layout, error) {
	built, err := c.switchedOn(ctx, s)
	if err != nil {
		return nil, err
	}
	return c.Layout(s, built)
}

// ComponentsOn returns the ids of the components the stored switches turn
// on (PHP PipelineCatalog::componentsOn): a component starts switched off
// and runs only once SettingEnabled names it.
func ComponentsOn(s *settings.Settings) []int64 {
	on, _ := s.Strings(SettingEnabled)
	off, _ := s.Strings(SettingDisabled)
	var ids []int64
	for _, stageID := range on {
		if id, ok := components.IDOf(stageID); ok && !slices.Contains(off, stageID) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (c *Catalog) switchedOn(ctx context.Context, s *settings.Settings) ([]*components.Component, error) {
	ids := ComponentsOn(s)
	if len(ids) == 0 {
		return nil, nil
	}
	return c.cfg.Components.Only(ctx, ids)
}

// StageOf returns the id of the stage whose options a setting is, by the
// prefixes each stage of the configuration or of Shieldon declares
// (StageDescription.Settings), and false for any other setting.
func (c *Catalog) StageOf(key string) (string, bool) {
	for _, entry := range slices.Concat(c.configured, c.builtins) {
		for _, prefix := range entry.Stage.Settings {
			if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
				return entry.ID(), true
			}
		}
	}
	return "", false
}

// Builder returns what builds the stage of an entry of layout under s, as
// the firewall builds it: a component as a components.Stage, the app's
// stage by its Spec, a built-in by its override or from the settings. The
// Rule components page's dry run (Trial) and the firewall use it alike.
func (c *Catalog) Builder(ctx context.Context, s *settings.Settings, layout *Layout) func(Entry) (inspection.Stage, error) {
	b := Build{Settings: s, Layout: layout}
	return func(entry Entry) (inspection.Stage, error) {
		if entry.Component != nil {
			return components.NewStage(entry.Component), nil
		}
		factory, ok := c.factories[entry.ID()]
		if !ok {
			return nil, &StageError{ID: entry.ID(), Err: errNotInCatalog}
		}
		stage, err := factory(ctx, b)
		if err == nil && stage == nil {
			err = errNoStage
		}
		if err != nil {
			return nil, &StageError{ID: entry.ID(), Err: err}
		}
		return stage, nil
	}
}

var (
	errNotInCatalog = errors.New("the catalog has no such stage")
	errNoStage      = errors.New("its factory built no stage")
)

// StageError is a stage of the pipeline that could not be built: a
// factory's error, a stage's options that do not fit, or a store the
// stage needs and the catalog is not given (*MissingStoreError).
type StageError struct {
	ID  string
	Err error
}

func (e *StageError) Error() string { return "pipeline: stage " + e.ID + ": " + e.Err.Error() }

// Unwrap returns the cause.
func (e *StageError) Unwrap() error { return e.Err }

// Pipeline returns the pipeline the firewall runs (shieldon.NewFirewall,
// actions.NewResolveChallenge): resolved for each request
// (ResolveStages).
func (c *Catalog) Pipeline() *inspection.InspectionPipeline {
	return inspection.NewResolvedPipeline(c)
}

// ResolveStages returns the stages switched on, in order, under the
// settings in force: read on every call, with the components switched on.
// The stages are built again only when either changed since the last
// call (a version stamp of every setting and of those components); while
// they have not, the stages built before are returned.
//
// Each call costs a read of the settings store (Config.Settings: the
// settings table, uncached), one of the components switched on when
// SettingEnabled names any, and a SHA-256 of every setting in force. A
// call meeting the stages in force takes no lock; one meeting a new
// version builds its stages under the catalog's lock, so the requests
// meeting it at the same time wait for that one build (a slow factory
// holds them), while those still meeting the stages in force do not.
//
// It returns the error of a store, or of a stage that cannot be built.
func (c *Catalog) ResolveStages(ctx context.Context) ([]inspection.Stage, error) {
	running, err := c.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return running.stages, nil
}

// InForce returns the layout the firewall runs now, as ResolveStages
// resolves it (and builds its stages when they changed).
func (c *Catalog) InForce(ctx context.Context) (*Layout, error) {
	running, err := c.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return running.layout, nil
}

func (c *Catalog) resolve(ctx context.Context) (*runningStages, error) {
	s, err := c.cfg.Settings.Load(ctx)
	if err != nil {
		return nil, err
	}
	built, err := c.switchedOn(ctx, s)
	if err != nil {
		return nil, err
	}
	version, err := stamp(s, built)
	if err != nil {
		return nil, err
	}
	if r := c.running.Load(); r != nil && r.version == version {
		return r, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Another request may have built this version while this one waited,
	// or this one read the settings just before the last change, or the
	// change was undone.
	for _, r := range []*runningStages{c.running.Load(), c.previous} {
		if r != nil && r.version == version {
			if r != c.running.Load() {
				// Built already: the two swap places, nothing is built.
				c.previous = c.running.Swap(r)
			}
			return r, nil
		}
	}
	// A stored component has an id.
	layout, _ := c.Layout(s, built)
	build := c.Builder(ctx, s, layout)
	r := &runningStages{version: version, layout: layout}
	for _, entry := range layout.Enabled() {
		stage, err := build(entry)
		if err != nil {
			return nil, err
		}
		r.stages = append(r.stages, stage)
	}
	c.previous = c.running.Swap(r)
	return r, nil
}

// stamp is the version of what the stages are built from: every setting
// in force (the stored layout and each stage's options) and the
// components switched on.
func stamp(s *settings.Settings, built []*components.Component) (string, error) {
	type component struct {
		ID         int64                 `json:"id"`
		Definition components.Definition `json:"definition"`
	}
	list := []component{}
	for _, c := range built {
		list = append(list, component{ID: c.ID(), Definition: c.Definition()})
	}
	stored := make([]bool, 0, 3)
	for _, key := range []string{SettingOrder, SettingEnabled, SettingDisabled} {
		stored = append(stored, s.IsStored(key))
	}
	data, err := json.Marshal(map[string]any{"settings": s.All(), "stored": stored, "components": list})
	if err != nil {
		return "", errors.Join(errors.New("pipeline: the settings cannot be stamped"), err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
