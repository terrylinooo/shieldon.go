package setup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/panel"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// The panel's order and switches are in force for real requests: each
// test sends requests through the middleware over the firewall
// Shieldon.Firewall builds, changes the stored layout as the Rule
// components page stores it (actions.ArrangePipeline over
// actions.UpdateSettings), and sends the next request to the same
// firewall, no restart.

// site is a firewall behind the middleware, logging each blocked
// request as an app's listener would.
type site struct {
	s       *Shieldon
	handler http.Handler
}

func serve(t *testing.T, s *Shieldon) *site {
	t.Helper()
	logged := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
		entry, err := logs.NewEntry(e.Visitor.IP(), e.Verdict.Action(), e.Verdict.Reason(), e.OccurredAt, logs.WithDetail(e.Verdict.Detail()))
		if err != nil {
			return err
		}
		return s.Logs.Append(ctx, entry)
	})
	shield, err := middleware.New(s.Firewall(shieldon.WithEvents(dispatch.New(logged))), middleware.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return &site{s: s, handler: shield(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))}
}

// get sends GET path from ip with the user agent, and returns the status.
func (x *site) get(t *testing.T, ip, userAgent, path string) int {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.RemoteAddr = ip + ":40000"
	r.Header.Set("User-Agent", userAgent)
	w := httptest.NewRecorder()
	x.handler.ServeHTTP(w, r)
	return w.Code
}

// lastReason is the reason of the newest log entry.
func (x *site) lastReason(t *testing.T) enums.Reason {
	t.Helper()
	q, _ := logs.NewQuery()
	entries, err := x.s.Logs.Query(context.Background(), q)
	if err != nil || len(entries) == 0 {
		t.Fatalf("no log: %v", err)
	}
	return entries[0].Reason()
}

// update is what the panel stores the settings with.
func update(s *Shieldon) *actions.UpdateSettings {
	return actions.NewUpdateSettings(s.Settings, panel.PanelSchema(nil), actions.UpdateSettingsConfig{Static: settings.Nest(panel.DefaultSettings())})
}

// put stores settings as the Settings page does.
func put(t *testing.T, s *Shieldon, values map[string]any) {
	t.Helper()
	if _, err := update(s).Update(context.Background(), values, nil); err != nil {
		t.Fatal(err)
	}
}

// arrange stores the layout as the Rule components page saves it: the
// order with first moved to the front (none: as it stands), and the
// stages switched on and off.
func arrange(t *testing.T, s *Shieldon, first []string, on, off []string) {
	t.Helper()
	ctx := context.Background()
	in, err := s.Catalog.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	layout, _, err := s.Catalog.Current(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	order := slices.Clone(first)
	for _, id := range layout.IDs() {
		if !slices.Contains(first, id) {
			order = append(order, id)
		}
	}
	var disabled []string
	for _, entry := range layout.Entries() {
		if id := entry.ID(); (!entry.Enabled || slices.Contains(off, id)) && !slices.Contains(on, id) {
			disabled = append(disabled, id)
		}
	}
	if _, _, err := actions.NewArrangePipeline(update(s)).Arrange(ctx, layout, order, disabled, true); err != nil {
		t.Fatal(err)
	}
}

// deciding is a firewall of the IP, user agent and header rules: denyBoth
// has the first deny 203.0.113.0/24 and the second curl.
func deciding(t *testing.T, c Config) *Shieldon {
	t.Helper()
	c.Firewall.Stages = []pipeline.Spec{pipeline.Builtin(pipeline.IDIP), pipeline.Builtin(pipeline.IDUserAgent), pipeline.Builtin(pipeline.IDHeader)}
	s := build(t, c)
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func denyBoth(t *testing.T, s *Shieldon) {
	t.Helper()
	put(t, s, map[string]any{"rules.ip.deny": []string{"203.0.113.0/24"}, "rules.user_agent.deny": []string{"curl"}})
}

// switchesAndOrder runs scenarios a and b on one firewall; c of the same
// database answers the next request after each change made through s.
func switchesAndOrder(t *testing.T, s, other *Shieldon) {
	t.Helper()
	x, y := serve(t, s), serve(t, other)
	denyBoth(t, s)
	for _, site := range []*site{x, y} {
		if got := site.get(t, "203.0.113.9", "Mozilla/5.0", "/"); got != http.StatusForbidden {
			t.Fatalf("the IP rule: %d", got)
		}
	}
	// a) Switched off: the next request passes; on again: denied.
	arrange(t, s, nil, nil, []string{pipeline.IDIP})
	for _, site := range []*site{x, y} {
		if got := site.get(t, "203.0.113.9", "Mozilla/5.0", "/"); got != http.StatusOK {
			t.Fatalf("the IP rule off: %d", got)
		}
	}
	arrange(t, s, nil, []string{pipeline.IDIP}, nil)
	for _, site := range []*site{x, y} {
		if got := site.get(t, "203.0.113.9", "Mozilla/5.0", "/"); got != http.StatusForbidden {
			t.Fatalf("the IP rule on again: %d", got)
		}
	}
	// b) The user agent and the header rules both decide a request by curl
	// without an X-Site header: the first in the order does, and the log
	// says which.
	put(t, s, map[string]any{"rules.header.require": []string{"x-site"}})
	for _, site := range []*site{x, y} {
		if got := site.get(t, "198.51.100.9", "curl/8", "/"); got != http.StatusForbidden || site.lastReason(t) != enums.ReasonUserAgentDenied {
			t.Fatalf("the user agent rule first: %d", got)
		}
	}
	arrange(t, s, []string{pipeline.IDIP, pipeline.IDHeader}, nil, nil)
	for _, site := range []*site{x, y} {
		if got := site.get(t, "198.51.100.9", "curl/8", "/"); got != http.StatusForbidden || site.lastReason(t) != enums.ReasonHeaderDenied {
			t.Fatalf("the header rule first: %d, %s", got, site.lastReason(t))
		}
	}
}

func TestThePanelsSwitchesAndOrderAreInForce(t *testing.T) {
	s := deciding(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}})
	switchesAndOrder(t, s, s)
}

// d) Two processes on one SQLite file: each its own connection, stores,
// catalog and firewall.
func TestTwoProcessesOnOneSQLiteDatabaseRunTheSameSwitches(t *testing.T) {
	db, file := sqltest.OpenSQLite(t)
	first := deciding(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverSQLite, Connection: db}})
	second := deciding(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverSQLite, Connection: sqltest.Open(t, file)}})
	switchesAndOrder(t, first, second)
}

// g) The same on real MySQL and PostgreSQL, two connections each.
func TestThePanelsSwitchesOnRealDatabases(t *testing.T) {
	if len(realDatabases()) == 0 {
		t.Skip("set SHIELDON_TEST_MYSQL_DSN or SHIELDON_TEST_PGSQL_DSN (scripts/sql-databases.sh)")
	}
	for driver, db := range realDatabases() {
		t.Run(string(driver), func(t *testing.T) {
			b := make([]byte, 4)
			_, _ = rand.Read(b)
			prefix := "t" + hex.EncodeToString(b) + "_"
			first := deciding(t, Config{Database: DatabaseConfig{Driver: driver, Connection: db, Prefix: &prefix}})
			t.Cleanup(func() {
				_ = panel.SQLSchema(first.Database).Drop(context.Background())
				_ = sqlstore.NewSchema(first.Database).Drop(context.Background())
			})
			second := deciding(t, Config{Database: DatabaseConfig{Driver: driver, Connection: db, Prefix: &prefix}})
			switchesAndOrder(t, first, second)
		})
	}
}

// c) A component stored in the components' store decides a request
// while it is switched on, and not once it is off.
func TestAComponentSwitchedOnDecides(t *testing.T) {
	ctx := context.Background()
	s := deciding(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}})
	repo := s.Catalog.Components()
	condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/wp-admin", "", false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := components.NewComponent("Old admin paths", "", enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition})
	if err == nil {
		c, err = repo.Add(ctx, c)
	}
	if err != nil {
		t.Fatal(err)
	}
	stage, _ := c.StageID()
	x := serve(t, s)
	if got := x.get(t, "198.51.100.7", "Mozilla/5.0", "/wp-admin/"); got != http.StatusOK {
		t.Fatalf("a component off: %d", got)
	}
	arrange(t, s, nil, []string{stage}, nil)
	if got := x.get(t, "198.51.100.7", "Mozilla/5.0", "/wp-admin/"); got != http.StatusForbidden || x.lastReason(t) != enums.ReasonCustomRule {
		t.Fatalf("a component on: %d", got)
	}
	if got := x.get(t, "198.51.100.7", "Mozilla/5.0", "/"); got != http.StatusOK {
		t.Fatalf("another path: %d", got)
	}
	arrange(t, s, nil, nil, []string{stage})
	if got := x.get(t, "198.51.100.7", "Mozilla/5.0", "/wp-admin/"); got != http.StatusOK {
		t.Fatalf("a component off again: %d", got)
	}
}

// counting is an app's stage whose builds are counted.
type counting struct{}

func (counting) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

func (c *counting) Describe() inspection.StageDescription {
	return inspection.StageDescription{ID: "counted", Name: "Counted", Kind: enums.StageKindRule, Cost: enums.StageCostMemory}
}

// e) A stage switched off is never built, and one switched on is built
// once while nothing changes, again when a setting does; requests at once
// share one build.
func TestStagesAreBuiltOnlyWhenSwitchedOnAndChanged(t *testing.T) {
	var counted, rdns atomic.Int32
	s := build(t, Config{
		Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory},
		Firewall: FirewallConfig{
			Stages: []pipeline.Spec{
				pipeline.Builtin(pipeline.IDIP),
				pipeline.Lazy((*counting)(nil), func(context.Context, pipeline.Build) (inspection.Stage, error) {
					counted.Add(1)
					return &counting{}, nil
				}),
			},
			Overrides: map[string]pipeline.Factory{pipeline.IDRDNS: func(context.Context, pipeline.Build) (inspection.Stage, error) {
				rdns.Add(1)
				return &counting{}, nil
			}},
		},
	})
	x := serve(t, s)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = "198.51.100." + string(rune('1'+i)) + ":1"
			x.handler.ServeHTTP(httptest.NewRecorder(), r)
		}()
	}
	wg.Wait()
	if counted.Load() != 1 || rdns.Load() != 0 {
		t.Fatalf("built %d and %d times", counted.Load(), rdns.Load())
	}
	put(t, s, map[string]any{"rules.ip.deny": []string{"192.0.2.0/24"}})
	x.get(t, "198.51.100.1", "Mozilla/5.0", "/")
	x.get(t, "198.51.100.1", "Mozilla/5.0", "/")
	if counted.Load() != 2 {
		t.Fatalf("built %d times", counted.Load())
	}
	arrange(t, s, nil, nil, []string{"counted"})
	x.get(t, "198.51.100.1", "Mozilla/5.0", "/")
	if counted.Load() != 2 || rdns.Load() != 0 {
		t.Fatalf("built %d and %d times", counted.Load(), rdns.Load())
	}
	// The DNS rule switched on: the app's override builds it.
	arrange(t, s, nil, []string{pipeline.IDRDNS}, nil)
	x.get(t, "198.51.100.1", "Mozilla/5.0", "/")
	if rdns.Load() != 1 {
		t.Fatalf("built %d times", rdns.Load())
	}
}

// The panel given its own settings and rules stores: they are the
// configured ones, so the switches the panel stores there are in force
// for the firewall, and the panel and the firewall agree.
func TestThePanelsOwnStoresAreTheFirewalls(t *testing.T) {
	ctx := context.Background()
	given := storage.NewInMemorySettingsRepository()
	givenRules := storage.NewInMemoryRuleRepository(clock.NewFrozen(now))
	givenLogs := storage.NewInMemoryLogRepository()
	givenEdge := storage.NewInMemoryEdgeStateRepository()
	s := deciding(t, Config{
		Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory},
		Panel: PanelConfig{SecretKey: strings.Repeat("k", panel.MinSecretKey), Firewall: panel.Firewall{
			Settings: given, Rules: givenRules, Logs: givenLogs, EdgeState: givenEdge,
		}},
	})
	if s.Settings != given || s.Rules != givenRules || s.Logs != givenLogs || s.EdgeState != givenEdge || s.Catalog.Loader().Store() != given || s.Catalog.Rules() != givenRules {
		t.Fatal("the panel's stores are not the configured ones")
	}
	opts, err := s.PanelOptions()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := panel.New(opts); err != nil {
		t.Fatal(err)
	}
	x := serve(t, s)
	// Stored in the panel's store, as its Settings page stores them.
	if _, err := actions.NewUpdateSettings(given, panel.PanelSchema(nil), actions.UpdateSettingsConfig{Static: settings.Nest(panel.DefaultSettings())}).
		Update(ctx, map[string]any{"rules.ip.deny": []string{"203.0.113.0/24"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := x.get(t, "203.0.113.9", "Mozilla/5.0", "/"); got != http.StatusForbidden {
		t.Fatalf("the IP rule: %d", got)
	}
	arrange(t, s, nil, nil, []string{pipeline.IDIP})
	if stored, _ := given.All(ctx); stored[pipeline.SettingDisabled] == nil {
		t.Fatalf("not stored in the panel's store: %v", stored)
	}
	if got := x.get(t, "203.0.113.9", "Mozilla/5.0", "/"); got != http.StatusOK {
		t.Fatalf("the IP rule off: %d", got)
	}
}

// A catalog, a catalog's pipeline or a pipeline built in code, given to
// the panel beside the configured one, is refused: the firewall would
// run another.
func TestThePanelIsGivenNoOtherCatalog(t *testing.T) {
	other := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}})
	for _, c := range []struct {
		fw   panel.Firewall
		want string
	}{
		{panel.Firewall{Catalog: other.Catalog}, "Panel.Firewall.Catalog"},
		{panel.Firewall{Pipeline: other.Pipeline()}, "Panel.Firewall.Pipeline"},
		// A pipeline built in code: Shieldon.Firewall would run the
		// catalog's stages while the panel showed these.
		{panel.Firewall{Pipeline: inspection.NewInspectionPipeline()}, "Config.Firewall.Stages"},
	} {
		_, err := Build(Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{Firewall: c.fw}})
		refused(t, err, "panel.firewall", c.want)
	}
	// The panel is always given the catalog Shieldon.Firewall runs.
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{SecretKey: strings.Repeat("k", panel.MinSecretKey)}})
	if opts, err := s.PanelOptions(); err != nil || opts.Firewall.Pipeline != nil || opts.Firewall.Catalog != s.Catalog {
		t.Fatalf("%v", err)
	}
}
