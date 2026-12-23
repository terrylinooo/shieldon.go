package setup

import (
	"context"
	"database/sql/driver"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/panel"
)

// environment is the System page's account of s's configuration.
func environment(t *testing.T, s *Shieldon) panel.Environment {
	t.Helper()
	opts, err := s.PanelOptions()
	if err != nil {
		t.Fatal(err)
	}
	return opts.Firewall.Environment
}

// entry is the storage entry id, its status and driver ("" for none).
func entry(env panel.Environment, id string) (enums.StorageStatus, string) {
	i := slices.IndexFunc(env.Storage, func(e panel.StorageEntry) bool { return e.ID == id })
	e := env.Storage[i]
	driver := ""
	if e.Driver != nil {
		driver = *e.Driver
	}
	return e.Status, driver
}

func variable(env panel.Environment, name string) any {
	i := slices.IndexFunc(env.Variables, func(r panel.SystemRow) bool { return r.ID == name })
	return env.Variables[i].Value
}

func TestTheEnvironmentInMemory(t *testing.T) {
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{SecretKey: secret}})
	env := environment(t, s)
	if env.ConfigFile != ConfigSource || env.Database != "memory" || len(env.Variables) != 9 ||
		variable(env, EnvPanelSecretKey) != true || variable(env, EnvPanelSessionMinutes) != nil || variable(env, EnvTrustedProxyPreset) != nil || variable(env, EnvDatabasePath) != nil {
		t.Fatalf("%+v", env)
	}
	for _, id := range []string{"counters", "rules", "logs", "settings"} {
		if status, driver := entry(env, id); status != enums.StorageStatusSingleServer || driver != "memory" {
			t.Errorf("%s: %s %s", id, status, driver)
		}
	}
	checks := env.Checks(t.Context())
	if len(checks) != 1 || checks[0].Status != enums.HealthStatusWarn || !strings.HasPrefix(checks[0].Detail, "driver memory") {
		t.Fatalf("%+v", checks)
	}
}

func TestTheEnvironmentOfTheFileDriver(t *testing.T) {
	dir := t.TempDir()
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile, Path: dir}, Panel: PanelConfig{SecretKey: secret, SessionMinutes: 20}})
	env := environment(t, s)
	if status, driver := entry(env, "counters"); status != enums.StorageStatusSingleServer || driver != "file" {
		t.Errorf("counters: %s %s", status, driver)
	}
	if variable(env, EnvPanelSessionMinutes) != 20 || variable(env, EnvDatabasePath) != dir {
		t.Fatalf("%+v", env.Variables)
	}
	checks := env.Checks(t.Context())
	if checks[0].Status != enums.HealthStatusWarn || !strings.Contains(checks[0].Detail, "driver file: the panel's accounts in \""+dir) {
		t.Fatalf("%+v", checks)
	}
}

func TestTheEnvironmentOfSQLite(t *testing.T) {
	c := sqliteConfig(t)
	prefix := "app_"
	c.Database.Prefix = &prefix
	c.Panel.SecretKey = secret
	s := build(t, c)
	env := environment(t, s)
	if variable(env, EnvDatabasePrefix) != "app_" {
		t.Fatalf("%+v", env.Variables)
	}
	for _, id := range []string{"counters", "rules"} {
		if status, driver := entry(env, id); status != enums.StorageStatusSingleServer || driver == "" {
			t.Errorf("%s: %s %s", id, status, driver)
		}
	}
	if checks := env.Checks(t.Context()); checks[0].Status != enums.HealthStatusOK || checks[0].Detail != "sqlite answers" {
		t.Fatalf("%+v", checks)
	}
	// The database gone.
	_ = c.Database.Connection.Close()
	if checks := env.Checks(t.Context()); checks[0].Status != enums.HealthStatusFail || checks[0].Detail != "sqlite does not answer" {
		t.Fatalf("%+v", checks)
	}
}

// On MySQL and PostgreSQL every server shares the data; the counters in a
// cache of the app's are its own.
func TestTheEnvironmentOfASharedDatabase(t *testing.T) {
	scripted := &sqltest.Scripted{Answer: func(string, []driver.NamedValue) (*sqltest.Result, error) { return sqltest.One(int64(1)), nil }}
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMySQL, Connection: sqltest.OpenScripted(t, scripted)}, Panel: PanelConfig{SecretKey: secret}})
	env := environment(t, s)
	if status, _ := entry(env, "counters"); status != enums.StorageStatusShared {
		t.Errorf("counters: %s", status)
	}
	if status, _ := entry(env, "rules"); status != enums.StorageStatusDatabase {
		t.Errorf("rules: %s", status)
	}
	s = build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{SecretKey: secret},
		Counters: StoreConfig{Driver: enums.StoreDriverCache, Cache: fakes.NewArrayCache()}})
	env = environment(t, s)
	i := slices.IndexFunc(env.Storage, func(e panel.StorageEntry) bool { return e.ID == "counters" })
	if e := env.Storage[i]; e.Status != enums.StorageStatusCustom || e.Class == nil || *e.Class != "*fakes.ArrayCache" {
		t.Fatalf("%+v", e)
	}
}

// The app's own Environment fields are kept, each one it leaves empty is
// the configuration's, and its health checks run after the
// configuration's.
func TestTheAppsEnvironmentIsKeptFieldByField(t *testing.T) {
	own := panel.HealthCheck{Label: "Queue", Status: enums.HealthStatusOK, Detail: "the app's"}
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{SecretKey: secret,
		Firewall: panel.Firewall{Environment: panel.Environment{
			ConfigFile: "app.toml",
			Checks:     func(context.Context) []panel.HealthCheck { return []panel.HealthCheck{own} },
		}}}})
	env := environment(t, s)
	if env.ConfigFile != "app.toml" || env.Database != "memory" || len(env.Variables) != 9 || len(env.Storage) != 4 || env.Sources["database"].Env != EnvDatabaseDriver {
		t.Fatalf("%+v", env)
	}
	checks := env.Checks(t.Context())
	if len(checks) != 2 || !strings.HasPrefix(checks[0].Detail, "driver memory") || checks[1] != own {
		t.Fatalf("%+v", checks)
	}
	// Every field the app gives is its own.
	app := panel.Environment{
		Sources:   map[string]panel.Source{"x": {Config: "x"}},
		Variables: []panel.SystemRow{{ID: "APP_X"}},
		Storage:   []panel.StorageEntry{{ID: "counters"}},
		Database:  "custom",
	}
	s = build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{SecretKey: secret, Firewall: panel.Firewall{Environment: app}}})
	env = environment(t, s)
	if len(env.Sources) != 1 || len(env.Variables) != 1 || env.Variables[0].ID != "APP_X" || len(env.Storage) != 1 || env.Database != "custom" || env.ConfigFile != ConfigSource {
		t.Fatalf("%+v", env)
	}
}
