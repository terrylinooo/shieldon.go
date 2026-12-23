package panel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strings"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// The System page (PHP SystemReport and shieldon:doctor): how this
// install is set up and whether it is healthy. Read only; a secret is
// only "set" or not, and no check's detail quotes one.

// Environment is what the System page says of the app's configuration:
// where each value comes from and where each kind of data is kept.
// setup.Shieldon.PanelOptions fills it; its zero value names no source.
type Environment struct {
	// Sources are where the System page's rows come from, by row id
	// ("panel_path"): the configuration key and the environment variable.
	Sources map[string]Source
	// Variables are the environment variables the configuration reads,
	// each with its value, a secret only set or not (SystemRow.Kind
	// "secret").
	Variables []SystemRow
	// Storage is where each kind of data is kept. nil: what the panel
	// tells from the stores' types.
	Storage []StorageEntry
	// ConfigFile is where the variables are read, "" for none.
	ConfigFile string
	// Database is the database driver (setup's database.driver), "" for
	// none.
	Database string
	// Checks are health checks of the app's own (the database answers),
	// run before the panel's.
	Checks func(ctx context.Context) []HealthCheck
}

// Source is where a value comes from: its configuration key and its
// environment variable, "" for none.
type Source struct {
	Config, Env string
}

// SystemRow is a row of the System page (the contract's SystemRow).
type SystemRow struct {
	ID      string  `json:"id"`
	Value   any     `json:"value"`
	Kind    string  `json:"kind"`
	Config  *string `json:"config"`
	Env     *string `json:"env"`
	Page    *string `json:"page"`
	Stored  bool    `json:"stored"`
	Command *string `json:"command"`
}

// StorageEntry is where a kind of data is kept (the contract's
// StorageEntry): Type "cache" or "database", Status an
// enums.StorageStatus.
type StorageEntry struct {
	ID     string              `json:"id"`
	Type   string              `json:"type"`
	Store  *string             `json:"store"`
	Driver *string             `json:"driver"`
	Table  *string             `json:"table"`
	Class  *string             `json:"class"`
	Status enums.StorageStatus `json:"status"`
	Config string              `json:"config"`
}

// HealthCheck is one line of the health checks: an empty Label continues
// the line before.
type HealthCheck struct {
	Label  string             `json:"label"`
	Status enums.HealthStatus `json:"status"`
	Detail string             `json:"detail"`
}

// The pages a row links to.
const (
	pageSettings   = "settings"
	pageComponents = "components"
	pageEdge       = "edge"
	pageUsers      = "users"
)

// row returns a row: kind text unless given.
func (e *Environment) row(id string, value any, kind string) SystemRow {
	r := SystemRow{ID: id, Value: value, Kind: kind}
	if source, ok := e.Sources[id]; ok {
		r.Config, r.Env = text(source.Config), text(source.Env)
	}
	return r
}

func (r SystemRow) on(page string) SystemRow {
	r.Page = &page
	return r
}

func (r SystemRow) storedIf(stored bool) SystemRow {
	r.Stored = stored
	return r
}

// getSystem answers GET /api/system: the rows, storage and health checks,
// without network calls.
func (p *Panel) getSystem(c *call) reply { return p.system(c, false) }

// runNetworkChecks answers POST /api/system/network-checks: the same, each
// edge firewall asked for its list.
func (p *Panel) runNetworkChecks(c *call) reply { return p.system(c, true) }

func (p *Panel) system(c *call, network bool) reply {
	ctx := c.ctx()
	f := &p.firewall
	env := &f.Environment
	s, settingsErr := f.settings(ctx)
	if settingsErr != nil {
		s, _ = f.defaultSettings()
	}
	layout, layoutErr := f.running(ctx)
	setting := func(id, key, kind string) SystemRow {
		value, _ := s.Get(key)
		if list, ok := value.([]string); ok {
			value = strings.Join(list, ", ")
		}
		return env.row(id, value, kind).on(pageSettings).storedIf(s.IsStored(key))
	}
	install := []SystemRow{
		env.row("shieldon", shieldon.Version, "text"),
		env.row("go", runtime.Version(), "text"),
		env.row("platform", runtime.GOOS+"/"+runtime.GOARCH, "text"),
		env.row("panel_path", p.path, "text"),
		env.row("auth_mode", "shieldon", "status"),
		env.row("session_minutes", int(p.sessions.lifetime.Minutes()), "number"),
		env.row("secret_key", true, "secret"),
		env.row("secure_cookie", p.sessions.secure, "bool"),
	}
	edgeSetup := f.edge(ctx, s)
	features := []SystemRow{
		env.row("firewall", !f.Disabled, "bool"),
		env.row("logs", !f.LogsDisabled, "bool"),
		setting("log_retention", "logs.retention_days", "number"),
		setting("captcha_driver", "captcha.driver", "text"),
		pipelineRow(env, layout),
		env.row("trusted_proxy", text(string(f.TrustedEdge)), "text"),
		setting("edge_drivers", "edge.drivers", "text").on(pageEdge),
	}
	for _, d := range edgeDrivers {
		status := "off"
		if slices.Contains(edgeSetup.names, d.name) {
			status = "incomplete"
			if _, built := edgeSetup.built[d.name]; built {
				status = "ready"
			}
		}
		features = append(features, env.row("edge_"+d.name, status, "status").on(pageEdge))
	}
	roles, _ := p.policy.Roles(ctx)
	features = append(features,
		setting("edge_dry_run", "edge.dry_run", "bool").on(pageEdge),
		env.row("two_factor", strings.Join(stringsOf(roles), ", "), "text").on(pageUsers),
	)
	if env.Database != "" {
		features = append(features, env.row("database", env.Database, "text"))
	}
	variables := env.Variables
	if variables == nil {
		variables = []SystemRow{}
	}
	report := &healthReport{}
	p.doctor(ctx, report, s, settingsErr, layout, layoutErr, edgeSetup, network)
	return jsonReply(http.StatusOK, map[string]any{
		"install":   install,
		"features":  features,
		"variables": variables,
		"storage":   f.storage(p),
		"health": map[string]any{
			"network": network,
			"counts":  report.counts(),
			"checks":  report.checks,
		},
		"config_file": text(env.ConfigFile),
	})
}

func stringsOf(roles []enums.Role) []string {
	out := make([]string, 0, len(roles))
	for _, role := range enums.Roles() {
		if slices.Contains(roles, role) {
			out = append(out, string(role))
		}
	}
	return out
}

// pipelineRow is how many stages are on ("9 of 15"), null when the
// panel is given no pipeline.
func pipelineRow(env *Environment, layout *pipeline.Layout) SystemRow {
	r := env.row("pipeline", nil, "text").on(pageComponents)
	if layout != nil {
		r.Value = fmt.Sprintf("%d of %d", len(layout.Enabled()), len(layout.Entries()))
		r.Stored = layout.Stored()
	}
	return r
}

// storage returns Environment.Storage, or what the stores' types tell.
func (f *firewall) storage(p *Panel) []StorageEntry {
	if f.Environment.Storage != nil {
		return f.Environment.Storage
	}
	return []StorageEntry{
		storeEntry("counters", "cache", p.limiter.counters, "Options.Counters"),
		storeEntry("rules", "database", f.Rules, "Firewall.Rules"),
		storeEntry("logs", "database", f.Logs, "Firewall.Logs"),
		storeEntry("settings", "database", f.Settings, "Firewall.Settings"),
	}
}

// storeEntry tells a store by its type: one of package storage's keeps
// its data in this process, on this server only; any other is the app's
// own, named by its type.
func storeEntry(id, kind string, store any, option string) StorageEntry {
	entry := StorageEntry{ID: id, Type: kind, Config: option}
	switch store.(type) {
	case *storage.InMemoryCounterStore, *storage.InMemoryRuleRepository, *storage.InMemoryLogRepository, *storage.InMemorySettingsRepository:
		entry.Driver, entry.Status = text("memory"), enums.StorageStatusSingleServer
	default:
		entry.Class, entry.Status = text(fmt.Sprintf("%T", store)), enums.StorageStatusCustom
	}
	return entry
}

// healthReport is the checks so far.
type healthReport struct {
	checks []HealthCheck
}

func (h *healthReport) add(label string, status enums.HealthStatus, detail string) {
	h.checks = append(h.checks, HealthCheck{Label: label, Status: status, Detail: detail})
}

// healthError is a health check's own finding, safe to show as it is.
type healthError string

func (e healthError) Error() string { return string(e) }

// check adds ok with the detail check returns, or fail with its error's
// safe description.
func (h *healthReport) check(label string, check func() (string, error)) bool {
	detail, err := check()
	if err != nil {
		h.add(label, enums.HealthStatusFail, describeEdge(err))
		return false
	}
	h.add(label, enums.HealthStatusOK, detail)
	return true
}

// counts is how many lines have each status, every status listed.
func (h *healthReport) counts() map[string]int {
	counts := map[string]int{}
	for _, status := range enums.HealthStatuses() {
		counts[string(status)] = 0
	}
	for _, c := range h.checks {
		counts[string(c.Status)]++
	}
	return counts
}

// doctor runs the health checks (PHP Doctor, those that make sense here).
func (p *Panel) doctor(ctx context.Context, out *healthReport, s *settings.Settings, settingsErr error, layout *pipeline.Layout, layoutErr error, e *edgeSetup, network bool) {
	f := &p.firewall
	if f.Environment.Checks != nil {
		out.checks = append(out.checks, f.Environment.Checks(ctx)...)
	}
	stores := []struct {
		label string
		read  func() error
	}{
		{"Rules store", func() error { _, err := f.Rules.Count(ctx, ""); return err }},
		{"Log store", func() error { all, _ := logs.NewQuery(); _, err := f.Logs.Count(ctx, all); return err }},
		{"Settings store", func() error { _, err := f.Settings.All(ctx); return err }},
		{"Edge state store", func() error { _, err := f.EdgeState.Syncs(ctx); return err }},
		{"Audit log", func() error { _, err := p.audit.Count(ctx, AuditQuery{}); return err }},
	}
	for _, store := range stores {
		out.check(store.label, func() (string, error) { return "readable", store.read() })
	}
	settingsOK := out.check("Settings (defaults and stored settings)", func() (string, error) { return "valid", settingsErr })
	if settingsOK {
		p.checkSecrets(ctx, out, s)
	}
	p.checkPipelineHealth(ctx, out, s, layout, layoutErr, settingsOK)
	out.check("CAPTCHA driver", func() (string, error) {
		driver, _ := s.Get("captcha.driver")
		if !slices.Contains(f.CaptchaDrivers, fmt.Sprint(driver)) {
			return "", healthError(fmt.Sprintf("%v is not one of %s", driver, strings.Join(f.CaptchaDrivers, ", ")))
		}
		return fmt.Sprint(driver), nil
	})
	p.checkTrustedProxy(ctx, out)
	p.checkEdge(ctx, out, s, e, network)
	p.checkSignIn(ctx, out)
}

// checkTrustedProxy reports whether the ranges the Edge firewalls page
// lists for the trusted edge are those the visitor factory trusts: a
// refresh the factory has not read yet (it reads them when it is built)
// makes them differ. Nothing is said without a factory behind an edge.
func (p *Panel) checkTrustedProxy(ctx context.Context, out *healthReport) {
	f := &p.firewall
	if f.visitors == nil || f.visitors.Edge() == "" {
		return
	}
	const label = "Trusted proxy ranges"
	trusted, _ := f.visitors.EdgeRanges()
	listed := f.EdgeRanges(ctx, f.visitors.Edge())
	if !slices.Equal(compact(trusted.Ranges), compact(listed.Ranges)) {
		out.add(label, enums.HealthStatusWarn, fmt.Sprintf("the visitor factory trusts %d %s ranges, but the Edge firewalls page lists %d that differ: restart the app so it reads the refreshed ranges, or give the factory and the panel the same ones",
			len(trusted.Ranges), f.visitors.Edge().Label(), len(listed.Ranges)))
		return
	}
	out.add(label, enums.HealthStatusOK, fmt.Sprintf("%d %s ranges, those the visitor factory trusts", len(trusted.Ranges), f.visitors.Edge().Label()))
}

// checkSecrets opens each credential stored in the settings.
func (p *Panel) checkSecrets(ctx context.Context, out *healthReport, s *settings.Settings) {
	var stored, unreadable []string
	for _, setting := range p.firewall.Schema.All() {
		key := setting.Key()
		if value, _ := s.Get(key); setting.Type() != enums.SettingTypeSecret || !s.IsStored(key) || value == nil {
			continue
		}
		stored = append(stored, key)
		if _, err := s.Secret(ctx, key, p.firewall.SettingsSecrets); err != nil {
			unreadable = append(unreadable, key)
		}
	}
	switch {
	case len(stored) == 0:
	case len(unreadable) > 0:
		out.add("Stored credentials", enums.HealthStatusFail, "cannot be decrypted, so the panel's secret key changed since they were stored: "+
			strings.Join(unreadable, ", ")+". Enter them again on the panel's Edge firewalls page")
	default:
		out.add("Stored credentials", enums.HealthStatusOK, fmt.Sprintf("%d encrypted and readable", len(stored)))
	}
}

// checkPipelineHealth reports the pipeline's order and what is wrong with it.
func (p *Panel) checkPipelineHealth(ctx context.Context, out *healthReport, s *settings.Settings, layout *pipeline.Layout, err error, settingsOK bool) {
	const label = "Inspection pipeline order"
	f := &p.firewall
	switch {
	case !settingsOK:
		out.add(label, enums.HealthStatusSkip, "needs the settings")
		return
	case err != nil:
		out.add(label, enums.HealthStatusFail, describeEdge(err))
		return
	case layout == nil:
		out.add(label, enums.HealthStatusSkip, "the app gives the panel no pipeline (panel.Firewall.Catalog)")
		return
	}
	if f.handBuilt {
		out.add("Inspection pipeline switches", enums.HealthStatusWarn,
			"the firewall runs a pipeline built in code (panel.Firewall.Pipeline): the order and the switches stored on the Rule components page do not apply to it; build it on a pipeline.Catalog (setup.Shieldon.Firewall)")
	} else if _, err := f.catalog.InForce(ctx); err != nil {
		out.add("Inspection pipeline stages", enums.HealthStatusFail, "the firewall cannot build its stages: "+describeStage(err))
	} else {
		out.add("Inspection pipeline stages", enums.HealthStatusOK, "the firewall runs the stages switched on here")
	}
	detail := "the order is the one the app configures"
	if layout.Moved() {
		detail = "the order was saved on the Rule components page; it differs from the app's"
	}
	out.add(label, enums.HealthStatusOK, fmt.Sprintf("%d of %d on; %s", len(layout.Enabled()), len(layout.Entries()), detail))
	overrides := layout.Overrides()
	for _, o := range []struct {
		what string
		ids  []string
	}{{"switched on", overrides.Enabled}, {"switched off", overrides.Disabled}} {
		if len(o.ids) > 0 {
			out.add("", enums.HealthStatusOK, fmt.Sprintf("%s against the app's configuration on the Rule components page: %s", o.what, strings.Join(o.ids, ", ")))
		}
	}
	if gone := layout.Unknown(); len(gone) > 0 {
		out.add("", enums.HealthStatusWarn, fmt.Sprintf("the stored order or switches name stages that are gone (%s): they are left out; save the order on the Rule components page to forget them", strings.Join(gone, ", ")))
	}
	temporary, _ := s.Int("bans.temporary_seconds", 0)
	for _, finding := range pipeline.Judge(layout, temporary > 0) {
		status, what := enums.HealthStatusOK, "order note"
		if finding.IsError() {
			status, what = enums.HealthStatusWarn, "order problem"
		}
		where := ""
		if finding.Stage != "" {
			where = " (" + finding.Stage
			if finding.Other != "" {
				where += ", " + finding.Other
			}
			where += ")"
		}
		out.add("", status, fmt.Sprintf("%s: %s%s", what, finding.Problem, where))
	}
}

// describeStage says why a stage cannot be built, safe to show: which
// stage, and the store it lacks or what the edge's errors would say.
func describeStage(err error) string {
	var stage *pipeline.StageError
	if !errors.As(err, &stage) {
		return describeEdge(err)
	}
	var missing *pipeline.MissingStoreError
	if errors.As(stage.Err, &missing) {
		return stage.ID + ": " + missing.Error()
	}
	return stage.ID + ": " + describeEdge(stage.Err)
}

// checkEdge reports the edge firewalls: each driver built from its
// settings, with network each asked for its list.
func (p *Panel) checkEdge(ctx context.Context, out *healthReport, s *settings.Settings, e *edgeSetup, network bool) {
	if len(e.names) == 0 {
		out.add("Edge firewalls", enums.HealthStatusOK, "none configured (edge.drivers)")
		return
	}
	out.add("Edge firewalls", enums.HealthStatusOK, strings.Join(e.names, ", "))
	for _, name := range e.names {
		label := "Edge " + name
		if problem, failed := e.problems[name]; failed {
			out.add(label, enums.HealthStatusFail, problem)
			continue
		}
		driver := e.built[name]
		if !network {
			out.add(label, enums.HealthStatusOK, providerOf(name)+", credentials set (the network checks ask it for its list)")
			continue
		}
		out.check(label, func() (string, error) {
			held, err := driver.Read(ctx)
			if err != nil {
				return "", err
			}
			n := len(held.Entries())
			noun := "entries"
			if n == 1 {
				noun = "entry"
			}
			return fmt.Sprintf("%s answered: %d %s held", providerOf(name), n, noun), nil
		})
	}
	out.check("Edge exclusions and cap", func() (string, error) {
		if _, err := e.safety(); err != nil {
			return "", err
		}
		limit, _ := s.Int("edge.max_entries", 1000)
		return fmt.Sprintf("at most %d bans per provider", limit), nil
	})
	if dry, _ := s.Bool("edge.dry_run", false); dry {
		out.add("Edge dry run", enums.HealthStatusWarn, "edge.dry_run is on: syncs only report what they would change")
	}
	syncs, err := p.firewall.EdgeState.Syncs(ctx)
	switch {
	case err != nil:
		out.add("Edge sync state", enums.HealthStatusWarn, `cannot be read, so the panel shows no sync: run "shieldon migrate"`)
		return
	case len(syncs) == 0:
		out.add("Edge sync state", enums.HealthStatusWarn, "no sync yet: run the app's edge sync (edge.Sync) and schedule it")
	}
	for _, sync := range syncs {
		status, detail := enums.HealthStatusOK, sync.SyncedAt.UTC().Format("2006-01-02 15:04:05")+" UTC"
		if !sync.Succeeded() {
			status = enums.HealthStatusWarn
		}
		if sync.Error != "" {
			detail += ": " + sync.Error
		}
		out.add("Edge last sync "+sync.Name, status, detail)
	}
}

// checkSignIn reports whether anyone can sign in.
func (p *Panel) checkSignIn(ctx context.Context, out *healthReport) {
	const label = "Admin panel sign-in"
	accounts, err := p.accounts.All(ctx)
	if err != nil {
		out.add(label, enums.HealthStatusFail, `the account store cannot be read, so no one can sign in: run "shieldon migrate"`)
		return
	}
	for _, a := range accounts {
		if a.Role == enums.RoleOwner {
			out.add(label, enums.HealthStatusOK, fmt.Sprintf("Shieldon accounts, sessions end after %d idle minutes", int(p.sessions.lifetime.Minutes())))
			return
		}
	}
	out.add(label, enums.HealthStatusWarn, `no Owner yet, so no one can sign in: run "shieldon admin create"`)
}
