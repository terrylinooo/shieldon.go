package setup

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
)

// env is a getenv over a map.
func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// refused checks that err is a *ConfigError of key whose message holds
// want.
func refused(t *testing.T, err error, key, want string) {
	t.Helper()
	var refusal *ConfigError
	if !errors.As(err, &refusal) || !errors.Is(err, ErrInvalidConfig) || refusal.Key != key || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want a refusal of %s holding %q", err, key, want)
	}
}

func TestLoadsAConfigurationFromJSON(t *testing.T) {
	c, err := LoadConfig([]byte(`{
		"database": {"driver": "file", "path": "/var/lib/shieldon", "prefix": ""},
		"counters": {"driver": "memory"},
		"panel": {
			"path": "/admin", "secret_key": "k", "session_minutes": 45, "secure_cookie": true,
			"cookie_name": "c", "app_name": "Shop", "locale": "fr",
			"sessions": {"driver": "database"}
		},
		"trusted_proxies": {"preset": "cloudflare", "proxies": ["10.0.0.0/8"], "ranges_dir": "/var/lib/shieldon/ranges"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	p := c.Panel
	if c.Database.Driver != enums.DatabaseDriverFile || c.Database.Path != "/var/lib/shieldon" || c.Database.Prefix == nil || *c.Database.Prefix != "" ||
		c.Counters.Driver != enums.StoreDriverMemory || p.Path != "/admin" || p.SecretKey != "k" || p.SessionMinutes != 45 || !p.SecureCookie ||
		p.CookieName != "c" || p.AppName != "Shop" || p.Locale != "fr" || p.Sessions.Driver != enums.StoreDriverDatabase ||
		c.TrustedProxies.Preset != enums.TrustedEdgeCloudflare || len(c.TrustedProxies.Proxies) != 1 || c.TrustedProxies.RangesDir != "/var/lib/shieldon/ranges" {
		t.Fatalf("got %+v", c)
	}
	if c, err := LoadConfig([]byte(`{"database": null, "panel": {"sessions": null}}`)); err != nil || c.Database.Prefix != nil {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestRefusesAJSONConfigurationNamingTheKey(t *testing.T) {
	for _, c := range []struct{ json, key, want string }{
		{`{`, "", "The configuration is not JSON"},
		{`null`, "", "The configuration must be a JSON object."},
		{`[]`, "", "The configuration must be a JSON object."},
		{`{"database": "sqlite"}`, "database", "database must be an object."},
		{`{"panel": {"sessions": []}}`, "panel.sessions", "panel.sessions must be an object."},
		{`{"databse": {}}`, "databse", `Unknown configuration key "databse".`},
		{`{"panel": {"sessions": {"drivr": "cache"}}}`, "panel.sessions.drivr", `Unknown configuration key "panel.sessions.drivr".`},
		{`{"database": {"connection": "mysql://"}}`, "database.connection",
			"database.connection cannot come from JSON: set Config.Database.Connection in the app's code."},
		{`{"counters": {"cache": "redis"}}`, "counters.cache", "set Config.Counters.Cache"},
		{`{"panel": {"hasher": {}}}`, "panel.hasher", "set Config.Panel.Hasher"},
		{`{"clock": 1}`, "clock", "set Config.Clock"},
		{`{"database": {"driver": 1}}`, "database.driver", "database.driver must be a string."},
		{`{"panel": {"session_minutes": "30"}}`, "panel.session_minutes", "panel.session_minutes must be a whole number."},
		{`{"panel": {"session_minutes": 1.5}}`, "panel.session_minutes", "panel.session_minutes must be a whole number."},
		{`{"panel": {"secure_cookie": "yes"}}`, "panel.secure_cookie", "panel.secure_cookie must be true or false."},
		{`{"trusted_proxies": {"proxies": "10.0.0.1"}}`, "trusted_proxies.proxies", "trusted_proxies.proxies must be a list of strings."},
		{`{"trusted_proxies": {"edge": "aws"}}`, "trusted_proxies.edge", `Unknown configuration key "trusted_proxies.edge".`},
	} {
		_, err := LoadConfig([]byte(c.json))
		refused(t, err, c.key, c.want)
	}
}

func TestReadsTheEnvironment(t *testing.T) {
	c, err := ConfigFromEnv(env(map[string]string{
		EnvDatabaseDriver: "file", EnvDatabasePath: "/srv/shieldon", EnvDatabasePrefix: "app_",
		EnvCountersDriver: "memory", EnvPanelSessionsDriver: "cache", EnvPanelPath: "/admin",
		EnvPanelSecretKey: "secret", EnvPanelSessionMinutes: "15",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != "file" || c.Database.Path != "/srv/shieldon" || *c.Database.Prefix != "app_" || c.Counters.Driver != "memory" ||
		c.Panel.Sessions.Driver != "cache" || c.Panel.Path != "/admin" || c.Panel.SecretKey != "secret" || c.Panel.SessionMinutes != 15 {
		t.Fatalf("got %+v", c)
	}
	if got := c.label(keyDatabaseDriver); got != "SHIELDON_DB_DRIVER (database.driver)" {
		t.Fatalf("label %q", got)
	}
	// Empty is unset.
	if c, err := ConfigFromEnv(env(map[string]string{EnvDatabasePrefix: "", EnvPanelSessionMinutes: ""})); err != nil || c.Database.Prefix != nil || len(c.from) != 0 {
		t.Fatalf("got %+v, %v", c, err)
	}
	_, err = ConfigFromEnv(env(map[string]string{EnvPanelSessionMinutes: "half an hour"}))
	refused(t, err, keyPanelSessionMinutes, `SHIELDON_PANEL_SESSION_MINUTES (panel.session_minutes) must be a whole number, "half an hour" given.`)
	// nil reads the process's environment.
	t.Setenv(EnvDatabaseDriver, "memory")
	if c, err := ConfigFromEnv(nil); err != nil || c.Database.Driver != "memory" {
		t.Fatalf("got %+v, %v", c, err)
	}
}

// A key the configuration sets wins over its variable, and the variable
// over the default; the database's place goes as one.
func TestTheConfigurationWinsOverTheEnvironment(t *testing.T) {
	vars := env(map[string]string{
		EnvDatabaseDriver: "file", EnvDatabasePath: "/srv/env", EnvDatabasePrefix: "env_",
		EnvCountersDriver: "memory", EnvPanelSessionsDriver: "memory", EnvPanelPath: "/env",
		EnvPanelSecretKey: "env secret", EnvPanelSessionMinutes: "15",
	})
	prefix := "cfg_"
	given := Config{
		Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory, Prefix: &prefix},
		Counters: StoreConfig{Driver: enums.StoreDriverDatabase},
		Panel: PanelConfig{Path: "/cfg", SecretKey: "cfg secret", SessionMinutes: 5,
			Sessions: StoreConfig{Driver: enums.StoreDriverCache}},
	}
	c, err := given.WithEnv(vars)
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != "memory" || c.Database.Path != "" || *c.Database.Prefix != "cfg_" || c.Counters.Driver != "database" ||
		c.Panel.Sessions.Driver != "cache" || c.Panel.Path != "/cfg" || c.Panel.SecretKey != "cfg secret" || c.Panel.SessionMinutes != 5 || len(c.from) != 0 {
		t.Fatalf("got %+v", c)
	}
	// Nothing set: everything from the environment.
	c, err = Config{}.WithEnv(vars)
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != "file" || c.Database.Path != "/srv/env" || *c.Database.Prefix != "env_" || c.Counters.Driver != "memory" ||
		c.Panel.Sessions.Driver != "memory" || c.Panel.Path != "/env" || c.Panel.SecretKey != "env secret" || c.Panel.SessionMinutes != 15 ||
		len(c.from) != 8 {
		t.Fatalf("got %+v", c)
	}
	// A driver file without a path takes the variable's.
	c, _ = Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile}}.WithEnv(vars)
	if c.Database.Path != "/srv/env" || c.label(keyDatabasePath) != "SHIELDON_DB_PATH (database.path)" || c.label(keyDatabaseDriver) != "database.driver" {
		t.Fatalf("got %+v", c)
	}
	// A connection says where: neither variable is read.
	c, _ = Config{Database: DatabaseConfig{Connection: &sql.DB{}}}.WithEnv(vars)
	if c.Database.Driver != "" || c.Database.Path != "" {
		t.Fatalf("got %+v", c)
	}
	// What came from the environment before stays so.
	first, _ := ConfigFromEnv(env(map[string]string{EnvPanelPath: "/first"}))
	c, _ = first.WithEnv(env(nil))
	if c.Panel.Path != "/first" || c.label(keyPanelPath) != "SHIELDON_PANEL_PATH (panel.path)" {
		t.Fatalf("got %+v", c)
	}
	_, err = Config{}.WithEnv(env(map[string]string{EnvPanelSessionMinutes: "x"}))
	refused(t, err, keyPanelSessionMinutes, "must be a whole number")
}

func TestShowsOnlyPlainValues(t *testing.T) {
	if got := shown("sqlite3"); got != `"sqlite3" given` {
		t.Fatal(got)
	}
	if got := shown("mysql://root:secret@db/shieldon"); got != "the value given is not shown (it may hold a secret)" {
		t.Fatal(got)
	}
}
