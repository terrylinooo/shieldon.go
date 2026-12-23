// Package setup builds every store of Shieldon, and the pieces of the
// firewall, the middleware and the admin panel that need them, from one
// configuration: the counterpart of the PHP package's config/shieldon.php
// ("database.connection" for every table, "counters.cache_store", the
// panel's sessions).
//
// A configuration says where everything is kept:
//
//   - database: the firewall's rules, logs, settings and edge state, and
//     the panel's accounts, two-factor policy and (by default) its
//     sessions and the counters. Driver memory (this process only: tests
//     and demos), sqlite, mysql or pgsql (the app's *sql.DB in
//     Connection: the module ships no SQL driver, so the app imports
//     one), or file (a directory, needing no driver; Go only).
//   - counters: the filters', the CAPTCHA's and the panel's sign-in
//     throttle: beside the tables (the default), in a cache of the app's
//     (Redis) or in memory.
//   - panel: the panel's options, and where its sessions are kept.
//
// Which suits what: memory is for tests and demos; file and sqlite keep
// everything on one server (file keeps the rules, bans and logs in
// memory even there); several servers behind a load balancer need mysql
// or pgsql, with the counters and the sessions beside the tables
// (database) or in a cache every server shares (a Redis), as the guide
// "Running on several servers" says.
//
// It comes from JSON (LoadConfig), from the SHIELDON_* environment
// variables (ConfigFromEnv), or from code, which alone can give the
// objects JSON cannot hold (a connection, a cache). A key the
// configuration sets wins over its environment variable, and the
// variable over the default (Config.WithEnv).
//
// Build checks a configuration and returns the stores; Shieldon.Migrate
// creates the tables. Nothing is global: the app mounts what Build gives.
// Building the stores by hand (sqlstore.NewRuleRepository,
// panel.NewSQLAccountStore, ...) stays the way for anything a
// configuration does not cover.
package setup

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/panel"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
)

// ErrInvalidConfig is wrapped by every *ConfigError.
var ErrInvalidConfig = errors.New("setup: invalid configuration")

// ConfigError is a configuration refused: Key names the key at fault
// ("database.connection"), Message says why, naming the environment
// variable too when the value came from one.
type ConfigError struct {
	Key     string
	Message string
}

func (e *ConfigError) Error() string { return e.Message }

// Unwrap returns ErrInvalidConfig.
func (e *ConfigError) Unwrap() error { return ErrInvalidConfig }

func refuse(key, format string, args ...any) *ConfigError {
	return &ConfigError{Key: key, Message: fmt.Sprintf(format, args...)}
}

// Config is where Shieldon keeps everything. The JSON keys are snake_case
// (LoadConfig); the fields tagged json:"-" are objects only code can
// give.
type Config struct {
	Database DatabaseConfig `json:"database"`
	// Counters keeps the filters' counters, the CAPTCHA's and the panel's
	// sign-in throttle and route limits (SHIELDON_COUNTERS_DRIVER).
	Counters StoreConfig `json:"counters"`
	Panel    PanelConfig `json:"panel"`
	// TrustedProxies is where the client's address is read behind: one
	// source for the middleware and the panel (Shieldon.Visitors).
	TrustedProxies TrustedProxiesConfig `json:"trusted_proxies"`
	// Firewall is the firewall's stages (code only).
	Firewall FirewallConfig `json:"-"`
	// Clock is the stores' time. nil: clock.System.
	Clock contracts.Clock `json:"-"`

	// from maps a key to the environment variable its value came from.
	from map[string]string
}

// DatabaseConfig is where every table is kept. memory is for tests and
// demos; file and sqlite are for one server; mysql and pgsql, which
// every server can reach, for several.
type DatabaseConfig struct {
	// Driver is memory (everything in this process: tests and demos; a
	// restart forgets the bans, the logs and the panel's accounts),
	// sqlite, mysql, pgsql (Connection) or file (Path)
	// (SHIELDON_DB_DRIVER). Required.
	Driver enums.DatabaseDriver `json:"driver,omitempty"`
	// Path is the directory of driver file (SHIELDON_DB_PATH). A SQLite
	// file is opened by the app, with its driver, and given as
	// Connection.
	Path string `json:"path,omitempty"`
	// Prefix is the SQL tables' prefix: nil for sqlstore.DefaultPrefix
	// ("shieldon_"), a pointer to "" for none (SHIELDON_DB_PREFIX; an
	// empty variable counts as unset, so no prefix comes from JSON or
	// code only). Refused with driver memory and file, which have no
	// tables.
	Prefix *string `json:"prefix,omitempty"`
	// Connection is the app's database, opened with the database/sql
	// driver it imports: required for sqlite, mysql and pgsql. The app
	// closes it.
	Connection *sql.DB `json:"-"`
}

// FirewallConfig is the stages the firewall runs (PHP shieldon.stages)
// and what Shieldon's own stages are built with. Build makes the catalog
// of them (Shieldon.Catalog), which the firewall (Shieldon.Firewall) and
// the panel share: the panel's order and switches are in force from the
// next request on.
type FirewallConfig struct {
	// Stages are the app's stages in their default order, switched on:
	// pipeline.Builtin for Shieldon's own (built from the settings in
	// force), pipeline.Instance or pipeline.Lazy for the app's. nil:
	// pipeline.DefaultStages(), the PHP package's; an empty, non-nil list
	// switches every stage off until the panel switches one on.
	Stages []pipeline.Spec
	// Overrides build built-in stages, by id, instead of Shieldon.
	Overrides map[string]pipeline.Factory
	// Components keeps the components built in the panel. nil: in
	// memory.
	Components components.Repository
	// Resolver does the DNS lookups of the trusted crawlers and the DNS
	// rule. nil: dns.NewSystemResolver().
	Resolver contracts.HostnameResolver
	// Traps are the honeypot's traps (a *honeypot.TrapFile). nil: none.
	Traps checks.TrapSource
	// Routes are the app's routes, which win over a probe pattern.
	Routes probes.AppRoutes
	// ProbeGroups are the scanner probes' groups. nil:
	// probes.DefaultGroups().
	ProbeGroups []probes.ProbeGroup
	// TrustedBots are the crawlers verified by DNS. nil:
	// checks.DefaultTrustedBots().
	TrustedBots []checks.TrustedBot
	// TrustedBotLimits are the trusted crawlers' DNS lookups a minute and
	// how long an outcome is remembered (pipeline.Config's). nil: the PHP
	// package's defaults.
	TrustedBotLimits *checks.TrustedBotConfig
	// HeaderDeny is the header rule's deny list.
	HeaderDeny []checks.HeaderFragments
}

// TrustedProxiesConfig is the proxies the client's address is read
// behind (PHP shieldon.trusted_proxies): Build makes the visitor factory
// of them (Shieldon.Visitors), which the middleware and the panel share,
// and the panel's Edge firewalls page shows its preset and ranges.
type TrustedProxiesConfig struct {
	// Preset is the edge network the site is behind: cloudflare, aws,
	// google or azure, its published ranges trusted and the client's
	// address read from its header (httpx.ForEdge); "" for none
	// (SHIELDON_TRUSTED_PROXY_PRESET). A wrong one gives every visitor
	// the edge's address, or lets a visitor choose its own.
	Preset enums.TrustedEdge `json:"preset,omitempty"`
	// Proxies are the addresses and CIDR ranges of the site's own
	// proxies (a load balancer), trusted beside the preset's ranges; the
	// client's address is read from X-Forwarded-For behind them without a
	// preset.
	Proxies []string `json:"proxies,omitempty"`
	// RangesDir is the directory the app refreshes the edge networks'
	// ranges into (httpx.WriteEdgeRanges): the preset's are read from
	// there when it has them (httpx.LoadEdgeRanges), and the panel lists
	// them. "": the ranges Shieldon ships. The factory reads them when
	// Build makes it: restart after a refresh (the System page warns
	// until then).
	RangesDir string `json:"ranges_dir,omitempty"`
}

// StoreConfig is where the counters, or the panel's sessions, are kept.
type StoreConfig struct {
	// Driver is database (beside the tables: their counters or sessions
	// table, the file driver's file cache; the default unless
	// database.driver is memory), cache (Cache) or memory (the default
	// with database.driver memory).
	Driver enums.StoreDriver `json:"driver,omitempty"`
	// Cache is the app's cache, required for driver cache: a Redis
	// adapter shared by every server, or storage/filecache.
	Cache contracts.Cache `json:"-"`
}

// PanelConfig is the admin panel's options (panel.Options) and where its
// sessions are kept.
type PanelConfig struct {
	// Path is where the panel is mounted: "/shieldon" by default
	// (SHIELDON_PANEL_PATH).
	Path string `json:"path,omitempty"`
	// SecretKey keys the sessions and seals the TOTP secrets: at least 32
	// random bytes, the same on every server and across restarts, kept
	// out of the code (SHIELDON_PANEL_SECRET_KEY). Without one there is
	// no panel (the stores are still built, for the command line).
	SecretKey string `json:"secret_key,omitempty"`
	// SessionMinutes is how long a session lasts without a request: 30 by
	// default (SHIELDON_PANEL_SESSION_MINUTES).
	SessionMinutes int `json:"session_minutes,omitempty"`
	// SecureCookie sends the session cookie over HTTPS only.
	SecureCookie bool   `json:"secure_cookie,omitempty"`
	CookieName   string `json:"cookie_name,omitempty"`
	AppName      string `json:"app_name,omitempty"`
	Locale       string `json:"locale,omitempty"`
	// Sessions is where the sessions are kept
	// (SHIELDON_PANEL_SESSIONS_DRIVER).
	Sessions StoreConfig `json:"sessions"`

	// The options of panel.Options a JSON file cannot hold. Visitors is
	// a visitor factory of the app's own, which then is
	// Shieldon.Visitors, instead of trusted_proxies (Build refuses
	// both).
	Visitors *httpx.VisitorFactory `json:"-"`
	// Audit keeps the audit log. nil: the configured database's
	// (panel.SQLAuditStore), or one in memory for driver memory or file.
	Audit panel.AuditStore `json:"-"`
	// Firewall is what the panel's pages show of the firewall: the trusted
	// edge, the CAPTCHA drivers... Its stores (Rules, Logs, Settings,
	// EdgeState), when nil, are the configured ones; given, they replace
	// the configured ones everywhere (Shieldon's fields, the catalog, the
	// firewall), so the panel and the firewall share them. Its Catalog is
	// the configuration's (Shieldon.Catalog): Build refuses a Catalog or a
	// Pipeline given here, which Shieldon.Firewall would not run; give
	// the app's stages in Config.Firewall.Stages (pipeline.Instance for
	// one built already). Each field of its Environment left empty is the
	// configuration's, and its Environment.Checks run after the
	// configuration's. Its Defaults and Schema are those of the settings
	// the catalog reads too. The rest (Disabled, LogsDisabled,
	// TrustedEdge, TrustedBots, CaptchaDrivers...) is the app's to give.
	Firewall panel.Firewall             `json:"-"`
	Logo     panel.LogoStore            `json:"-"`
	Hasher   panel.PasswordHasher       `json:"-"`
	Nonce    func(*http.Request) string `json:"-"`
	Logger   *slog.Logger               `json:"-"`
}

// The environment variables (ConfigFromEnv), and the keys they stand
// for.
const (
	EnvDatabaseDriver      = "SHIELDON_DB_DRIVER"             // database.driver
	EnvDatabasePath        = "SHIELDON_DB_PATH"               // database.path
	EnvDatabasePrefix      = "SHIELDON_DB_PREFIX"             // database.prefix
	EnvCountersDriver      = "SHIELDON_COUNTERS_DRIVER"       // counters.driver
	EnvPanelSessionsDriver = "SHIELDON_PANEL_SESSIONS_DRIVER" // panel.sessions.driver
	EnvPanelPath           = "SHIELDON_PANEL_PATH"            // panel.path
	EnvPanelSecretKey      = "SHIELDON_PANEL_SECRET_KEY"      // panel.secret_key
	EnvPanelSessionMinutes = "SHIELDON_PANEL_SESSION_MINUTES" // panel.session_minutes
	EnvTrustedProxyPreset  = "SHIELDON_TRUSTED_PROXY_PRESET"  // trusted_proxies.preset
)

// The keys messages name.
const (
	keyDatabaseDriver      = "database.driver"
	keyDatabasePath        = "database.path"
	keyDatabasePrefix      = "database.prefix"
	keyDatabaseConnection  = "database.connection"
	keyCountersDriver      = "counters.driver"
	keyCountersCache       = "counters.cache"
	keySessionsDriver      = "panel.sessions.driver"
	keySessionsCache       = "panel.sessions.cache"
	keyPanelPath           = "panel.path"
	keyPanelSecretKey      = "panel.secret_key"
	keyPanelSessionMinutes = "panel.session_minutes"
	keyFirewallStages      = "firewall.stages"
	keyPanelFirewall       = "panel.firewall"
	keyTrustedPreset       = "trusted_proxies.preset"
	keyTrustedProxies      = "trusted_proxies.proxies"
	keyPanelVisitors       = "panel.visitors"
)

// ConfigFromEnv returns the configuration the SHIELDON_* environment
// variables give, read with getenv (nil: os.Getenv). An empty variable
// counts as unset. It returns a *ConfigError for a
// SHIELDON_PANEL_SESSION_MINUTES that is not a whole number; every other
// value is checked by Build.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	c := Config{from: map[string]string{}}
	set := func(name, key string, field *string) {
		if v := getenv(name); v != "" {
			*field = v
			c.from[key] = name
		}
	}
	var driver, counters, sessions, prefix, minutes, preset string
	set(EnvDatabaseDriver, keyDatabaseDriver, &driver)
	set(EnvDatabasePath, keyDatabasePath, &c.Database.Path)
	set(EnvDatabasePrefix, keyDatabasePrefix, &prefix)
	set(EnvCountersDriver, keyCountersDriver, &counters)
	set(EnvPanelSessionsDriver, keySessionsDriver, &sessions)
	set(EnvPanelPath, keyPanelPath, &c.Panel.Path)
	set(EnvPanelSecretKey, keyPanelSecretKey, &c.Panel.SecretKey)
	set(EnvPanelSessionMinutes, keyPanelSessionMinutes, &minutes)
	set(EnvTrustedProxyPreset, keyTrustedPreset, &preset)
	c.TrustedProxies.Preset = enums.TrustedEdge(preset)
	c.Database.Driver = enums.DatabaseDriver(driver)
	c.Counters.Driver = enums.StoreDriver(counters)
	c.Panel.Sessions.Driver = enums.StoreDriver(sessions)
	if prefix != "" {
		c.Database.Prefix = &prefix
	}
	if minutes != "" {
		n, err := strconv.Atoi(minutes)
		if err != nil {
			return Config{}, refuse(keyPanelSessionMinutes, "%s must be a whole number, %s.", c.label(keyPanelSessionMinutes), shown(minutes))
		}
		c.Panel.SessionMinutes = n
	}
	return c, nil
}

// WithEnv returns c with what it leaves out taken from the environment
// variables (ConfigFromEnv, read with getenv; nil: os.Getenv): a key c
// sets wins over its variable, and the variable over the default. The
// code says what it says; the deploy says the rest.
//
// The database's place goes as one: when c says anything of it (a
// driver, a path or a connection), SHIELDON_DB_DRIVER is not read, and
// SHIELDON_DB_PATH only for a driver file without a path.
func (c Config) WithEnv(getenv func(string) string) (Config, error) {
	env, err := ConfigFromEnv(getenv)
	if err != nil {
		return Config{}, err
	}
	out := c
	out.from = map[string]string{}
	for key, name := range c.from {
		out.from[key] = name
	}
	take := func(key string) { out.from[key] = env.from[key] }
	db := c.Database
	switch {
	case db.Driver == "" && db.Path == "" && db.Connection == nil:
		out.Database.Driver, out.Database.Path = env.Database.Driver, env.Database.Path
		take(keyDatabaseDriver)
		take(keyDatabasePath)
	case db.Driver == enums.DatabaseDriverFile && db.Path == "":
		out.Database.Path = env.Database.Path
		take(keyDatabasePath)
	}
	if db.Prefix == nil {
		out.Database.Prefix = env.Database.Prefix
		take(keyDatabasePrefix)
	}
	if c.Counters.Driver == "" {
		out.Counters.Driver = env.Counters.Driver
		take(keyCountersDriver)
	}
	if c.Panel.Sessions.Driver == "" {
		out.Panel.Sessions.Driver = env.Panel.Sessions.Driver
		take(keySessionsDriver)
	}
	if c.Panel.Path == "" {
		out.Panel.Path = env.Panel.Path
		take(keyPanelPath)
	}
	if c.Panel.SecretKey == "" {
		out.Panel.SecretKey = env.Panel.SecretKey
		take(keyPanelSecretKey)
	}
	if c.Panel.SessionMinutes == 0 {
		out.Panel.SessionMinutes = env.Panel.SessionMinutes
		take(keyPanelSessionMinutes)
	}
	if c.TrustedProxies.Preset == "" {
		out.TrustedProxies.Preset = env.TrustedProxies.Preset
		take(keyTrustedPreset)
	}
	for key, name := range out.from {
		if name == "" {
			delete(out.from, key)
		}
	}
	return out, nil
}

// label names where the value of key came from: the key, or
// "VARIABLE (key)".
func (c Config) label(key string) string {
	if name := c.from[key]; name != "" {
		return name + " (" + key + ")"
	}
	return key
}

// fromEnv reports whether the value of key came from the environment.
func (c Config) fromEnv(key string) bool { return c.from[key] != "" }

// safeShown is a value a message may show: short and plain, nothing that
// could hold a password or a URL.
var safeShown = regexp.MustCompile(`^[\w .-]{0,32}$`)

// shown says what value was given, without showing one that may hold a
// secret.
func shown(value string) string {
	if safeShown.MatchString(value) {
		return strconv.Quote(value) + " given"
	}
	return "the value given is not shown (it may hold a secret)"
}

// jsonKeys are the keys a JSON configuration may hold, by section ("" is
// the top), and codeOnly the fields only code can give.
var (
	jsonKeys = map[string][]string{
		"":                {"database", "counters", "panel", "trusted_proxies"},
		"trusted_proxies": {"preset", "proxies", "ranges_dir"},
		"database":        {"driver", "path", "prefix"},
		"counters":        {"driver"},
		"panel":           {"path", "secret_key", "session_minutes", "secure_cookie", "cookie_name", "app_name", "locale", "sessions"},
		"panel.sessions":  {"driver"},
	}
	codeOnly = map[string]string{
		keyDatabaseConnection: "Database.Connection",
		"clock":               "Clock",
		"firewall":            "Firewall",
		keyCountersCache:      "Counters.Cache",
		keySessionsCache:      "Panel.Sessions.Cache",
		keyPanelVisitors:      "Panel.Visitors",
		"panel.audit":         "Panel.Audit",
		"panel.firewall":      "Panel.Firewall",
		"panel.logo":          "Panel.Logo",
		"panel.hasher":        "Panel.Hasher",
		"panel.nonce":         "Panel.Nonce",
		"panel.logger":        "Panel.Logger",
	}
)

// LoadConfig reads a configuration from JSON: an object of the keys of
// Config, in snake_case ({"database": {"driver": "file", "path":
// "/var/lib/myapp/shieldon"}}). It returns a *ConfigError naming the key
// for an unknown key, a key only code can give (a connection, a cache)
// or a value of the wrong type. Build checks the values; WithEnv adds the
// environment's.
func LoadConfig(data []byte) (Config, error) {
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		return Config{}, refuse("", "The configuration is not JSON: %v.", err)
	}
	if err := checkKeys(tree, ""); err != nil {
		return Config{}, err
	}
	var c Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	var typeErr *json.UnmarshalTypeError
	if err := decoder.Decode(&c); errors.As(err, &typeErr) {
		return Config{}, refuse(typeErr.Field, "%s must be %s.", typeErr.Field, kindName(typeErr.Type))
	}
	return c, nil
}

// checkKeys checks that value, at key, is an object (or null) of the keys
// the section may hold, and so on below it.
func checkKeys(value any, key string) error {
	if value == nil && key != "" {
		return nil
	}
	object, ok := value.(map[string]any)
	if !ok {
		if key == "" {
			return refuse("", "The configuration must be a JSON object.")
		}
		return refuse(key, "%s must be an object.", key)
	}
	names := make([]string, 0, len(object))
	for name := range object {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		full := strings.TrimPrefix(key+"."+name, ".")
		if field, ok := codeOnly[full]; ok {
			return refuse(full, "%s cannot come from JSON: set Config.%s in the app's code.", full, field)
		}
		if !slices.Contains(jsonKeys[key], name) {
			return refuse(full, "Unknown configuration key %q.", full)
		}
		if _, section := jsonKeys[full]; section {
			if err := checkKeys(object[name], full); err != nil {
				return err
			}
		}
	}
	return nil
}

// kindName says what a value of t is, in a message.
func kindName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Bool:
		return "true or false"
	case reflect.Int:
		return "a whole number"
	case reflect.Slice:
		return "a list of strings"
	default:
		return "a string"
	}
}
