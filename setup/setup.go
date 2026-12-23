package setup

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/panel"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/cachestore"
	"github.com/terrylinooo/shieldon.go/storage/filecache"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// DefaultBanSeconds is how long Shieldon.Firewall's temporary bans last:
// an hour, as the PHP package's bans.temporary_seconds.
const DefaultBanSeconds = 3600

// The files of driver file, in its directory.
const (
	AccountsFile        = "panel-accounts.json"
	TwoFactorPolicyFile = "panel-two-factor-policy.json"
	CacheDir            = "cache"
)

// Shieldon is every store a configuration builds, and what needs them.
// Build returns it; the app mounts what it gives. Its fields are the
// stores, to give to the stages, the actions and the edge sync as
// building them by hand would.
type Shieldon struct {
	// Driver is the configured database.driver.
	Driver enums.DatabaseDriver
	// Database is the SQL database every SQL store runs on: nil but for
	// sqlite, mysql and pgsql.
	Database *sqlstore.Database
	// Dir is the directory of driver file; "" for the others.
	Dir string

	// Rules, Logs, Settings and EdgeState are the configured stores, or
	// those given in Config.Panel.Firewall.
	Rules     rules.RuleRepository
	Logs      logs.Repository
	Settings  contracts.SettingsRepository
	EdgeState edge.StateRepository
	// Counters keeps the filters', the CAPTCHA's and the panel's
	// counters.
	Counters        contracts.CounterStore
	Accounts        panel.AccountStore
	TwoFactorPolicy panel.TwoFactorPolicy
	Sessions        panel.SessionStore
	// Audit keeps the panel's audit log: in the database for sqlite,
	// mysql and pgsql, in memory otherwise.
	Audit panel.AuditStore
	Clock contracts.Clock
	// Catalog is the stages the firewall runs (Config.Firewall), over the
	// settings in Settings and the components: the panel reads it, and
	// Pipeline runs it.
	Catalog *pipeline.Catalog
	// Visitors reads the client's address behind the trusted proxies
	// (Config.TrustedProxies, or Config.Panel.Visitors): give it to the
	// middleware (middleware.Options.Visitors); the panel has it already,
	// and shows its preset and ranges on the Edge firewalls page.
	Visitors *httpx.VisitorFactory

	pipeline *inspection.InspectionPipeline
	panel    *PanelConfig
	cfg      Config
	// counters and sessions are the drivers chosen for them.
	counters, sessions enums.StoreDriver
}

// Build checks cfg and builds its stores. It reads no environment
// variable: give it cfg.WithEnv(os.Getenv) for them. It returns a
// *ConfigError naming the key at fault, or the error of making the file
// driver's cache directory. The SQL tables are made by Migrate.
//
// With driver file, the panel's accounts and two-factor policy are JSON
// files in the directory (AccountsFile, TwoFactorPolicyFile) and the
// counters and sessions a file cache (CacheDir); the firewall's rules,
// logs, settings and edge state have no file store and are kept in
// memory, so the bans and logs are lost at a restart: give them a SQL
// database where that matters.
func Build(cfg Config) (*Shieldon, error) {
	driver, err := databaseDriver(cfg)
	if err != nil {
		return nil, err
	}
	prefix := sqlstore.DefaultPrefix
	if cfg.Database.Prefix != nil {
		prefix = *cfg.Database.Prefix
	}
	if _, err := sqlstore.NewDatabase(nil, enums.DialectSQLite, prefix); err != nil {
		return nil, refuse(keyDatabasePrefix, "%s must be empty or up to 32 letters, digits and underscores not starting with a digit, %s.",
			cfg.label(keyDatabasePrefix), shown(prefix))
	}
	if cfg.Database.Prefix != nil && (driver == enums.DatabaseDriverMemory || driver == enums.DatabaseDriverFile) &&
		(!cfg.fromEnv(keyDatabasePrefix) || cfg.fromEnv(keyDatabaseDriver)) {
		// A variable the configuration's driver cannot use is left out,
		// as one the configuration overrides.
		return nil, refuse(keyDatabasePrefix, "%s has no use with driver %s: it is the SQL tables' prefix.", cfg.label(keyDatabasePrefix), driver)
	}
	memory := driver == enums.DatabaseDriverMemory
	counters, err := storeDriver(cfg, cfg.Counters, keyCountersDriver, keyCountersCache, EnvCountersDriver, memory)
	if err != nil {
		return nil, err
	}
	sessions, err := storeDriver(cfg, cfg.Panel.Sessions, keySessionsDriver, keySessionsCache, EnvPanelSessionsDriver, memory)
	if err != nil {
		return nil, err
	}
	panelConfig, err := panelOptions(cfg)
	if err != nil {
		return nil, err
	}
	switch fw := cfg.Panel.Firewall; {
	case fw.Catalog != nil:
		return nil, refuse(keyPanelFirewall,
			"Panel.Firewall.Catalog is the configured one (Shieldon.Catalog): give the stages in Config.Firewall, so the firewall runs what the panel shows.")
	case fw.Pipeline != nil:
		return nil, refuse(keyPanelFirewall,
			"Panel.Firewall.Pipeline is a pipeline Shieldon.Firewall does not run: give its stages in Config.Firewall.Stages (pipeline.Instance, pipeline.Lazy), so the firewall runs what the panel shows; a firewall over a pipeline built in code (shieldon.NewFirewall) takes panel.New without setup's PanelOptions.")
	}
	visitors, err := visitorFactory(cfg)
	if err != nil {
		return nil, err
	}
	s := &Shieldon{Driver: driver, Clock: cfg.Clock, Visitors: visitors, panel: panelConfig, cfg: cfg, counters: counters, sessions: sessions}
	if s.Clock == nil {
		s.Clock = clock.System{}
	}
	switch driver {
	case enums.DatabaseDriverMemory, enums.DatabaseDriverFile:
		s.Rules = storage.NewInMemoryRuleRepository(s.Clock)
		s.Logs = storage.NewInMemoryLogRepository()
		s.Settings = storage.NewInMemorySettingsRepository()
		s.EdgeState = storage.NewInMemoryEdgeStateRepository()
	default:
		dialect, _ := driver.Dialect()
		// The prefix and the dialect are checked above.
		s.Database, _ = sqlstore.NewDatabase(cfg.Database.Connection, dialect, prefix)
		s.Rules = sqlstore.NewRuleRepository(s.Database, s.Clock)
		s.Logs = sqlstore.NewLogRepository(s.Database)
		s.Settings = sqlstore.NewSettingsRepository(s.Database)
		s.EdgeState = sqlstore.NewEdgeStateRepository(s.Database)
		s.Accounts = panel.NewSQLAccountStore(s.Database)
		s.TwoFactorPolicy = panel.NewSQLTwoFactorPolicy(s.Database)
		s.Audit = panel.NewSQLAuditStore(s.Database)
	}
	// The panel's firewall stores, when given, are the configured ones:
	// the firewall, the catalog and the panel all use them.
	given := cfg.Panel.Firewall
	if given.Rules != nil {
		s.Rules = given.Rules
	}
	if given.Logs != nil {
		s.Logs = given.Logs
	}
	if given.Settings != nil {
		s.Settings = given.Settings
	}
	if given.EdgeState != nil {
		s.EdgeState = given.EdgeState
	}
	if s.Audit == nil {
		s.Audit = panel.NewMemoryAuditStore()
	}
	var files contracts.Cache
	switch driver {
	case enums.DatabaseDriverMemory:
		s.Accounts = panel.NewMemoryAccountStore()
		s.TwoFactorPolicy = panel.NewMemoryTwoFactorPolicy()
	case enums.DatabaseDriverFile:
		s.Dir = cfg.Database.Path
		s.Accounts = panel.NewFileAccountStore(filepath.Join(s.Dir, AccountsFile))
		s.TwoFactorPolicy = panel.NewFileTwoFactorPolicy(filepath.Join(s.Dir, TwoFactorPolicyFile))
		if counters == enums.StoreDriverDatabase || sessions == enums.StoreDriverDatabase {
			cache, err := filecache.New(filepath.Join(s.Dir, CacheDir), s.Clock)
			if err != nil {
				return nil, fmt.Errorf("setup: %s: %w", keyDatabasePath, err)
			}
			files = cache
		}
	}
	s.Counters = s.counterStore(counters, cfg.Counters.Cache, files)
	s.Sessions = s.sessionStore(sessions, cfg.Panel.Sessions.Cache, files)
	if err := s.buildCatalog(cfg); err != nil {
		return nil, err
	}
	return s, nil
}

// buildCatalog makes the catalog of the configured stages over the
// settings as the panel reads them (its Defaults and Schema).
func (s *Shieldon) buildCatalog(cfg Config) error {
	fw := cfg.Firewall
	stages := fw.Stages
	if stages == nil {
		stages = pipeline.DefaultStages()
	}
	defaults := cfg.Panel.Firewall.Defaults
	if defaults == nil {
		defaults = panel.DefaultSettings()
	}
	catalog, err := pipeline.NewCatalog(pipeline.Config{
		Stages: stages, Overrides: fw.Overrides, Components: fw.Components,
		Settings: settings.NewLoader(s.Settings, defaults, panel.PanelSchema(cfg.Panel.Firewall.Schema)),
		Rules:    s.Rules, Counters: s.Counters, Clock: s.Clock, Resolver: fw.Resolver,
		Traps: fw.Traps, Routes: fw.Routes, ProbeGroups: fw.ProbeGroups, TrustedBots: fw.TrustedBots, HeaderDeny: fw.HeaderDeny,
		TrustedBotLimits: fw.TrustedBotLimits,
	})
	if err != nil {
		return refuse(keyFirewallStages, "firewall: %v", err)
	}
	s.Catalog, s.pipeline = catalog, catalog.Pipeline()
	return nil
}

func (s *Shieldon) counterStore(driver enums.StoreDriver, cache, files contracts.Cache) contracts.CounterStore {
	switch {
	case driver == enums.StoreDriverMemory:
		return storage.NewInMemoryCounterStore(s.Clock)
	case driver == enums.StoreDriverCache:
		files = cache
	case s.Database != nil:
		return sqlstore.NewCounterStore(s.Database, s.Clock)
	}
	// The default prefix is valid.
	store, _ := cachestore.NewCounterStore(files, s.Clock)
	return store
}

func (s *Shieldon) sessionStore(driver enums.StoreDriver, cache, files contracts.Cache) panel.SessionStore {
	switch {
	case driver == enums.StoreDriverMemory:
		return panel.NewMemorySessionStore(s.Clock.Now)
	case driver == enums.StoreDriverCache:
		return panel.NewCacheSessionStore(cache)
	case s.Database != nil:
		return panel.NewSQLSessionStore(s.Database, s.Clock.Now)
	}
	return panel.NewCacheSessionStore(files)
}

// databaseDriver checks database.driver and what goes with it.
func databaseDriver(cfg Config) (enums.DatabaseDriver, error) {
	db := cfg.Database
	label := cfg.label(keyDatabaseDriver)
	switch {
	case db.Driver == "" && (db.Path != "" || db.Connection != nil) && !cfg.fromEnv(keyDatabasePath):
		given := "database.connection"
		if db.Path != "" {
			given = "database.path"
		}
		return "", refuse(keyDatabaseDriver,
			"database.driver is required beside %s: memory, sqlite, mysql, pgsql or file, set where %s is (%s is not read when the configuration says where the database is).",
			given, given, EnvDatabaseDriver)
	case db.Driver == "":
		return "", refuse(keyDatabaseDriver, "database.driver is required: memory, sqlite, mysql, pgsql or file (or %s).", EnvDatabaseDriver)
	}
	driver, ok := enums.ParseDatabaseDriver(string(db.Driver))
	if !ok {
		return "", refuse(keyDatabaseDriver, "%s must be one of %s, %s.", label, list(enums.DatabaseDrivers()), shown(string(db.Driver)))
	}
	note := ""
	if cfg.fromEnv(keyDatabaseDriver) {
		note = " (" + EnvDatabaseDriver + ")"
	}
	pathLabel := cfg.label(keyDatabasePath)
	switch driver {
	case enums.DatabaseDriverMemory:
		if db.Path != "" {
			return "", refuse(keyDatabasePath, "%s has no use with driver memory%s: everything is kept in this process.", pathLabel, note)
		}
		if db.Connection != nil {
			return "", refuse(keyDatabaseConnection, "database.connection has no use with driver memory%s: everything is kept in this process.", note)
		}
	case enums.DatabaseDriverFile:
		if db.Path == "" {
			return "", refuse(keyDatabasePath, "database.path is required for driver file%s: the directory the files are kept in (or %s).", note, EnvDatabasePath)
		}
		if db.Connection != nil {
			return "", refuse(keyDatabaseConnection, "database.connection goes with driver sqlite, mysql or pgsql, not file.")
		}
	default:
		if db.Connection == nil {
			return "", refuse(keyDatabaseConnection,
				"database.connection is required for driver %s%s: the app's *sql.DB, opened with the database/sql driver it imports (this module ships none).",
				driver, note)
		}
		if db.Path != "" {
			return "", refuse(keyDatabasePath,
				"%s goes with driver file, not %s: open the database with the app's driver and give it as database.connection.", pathLabel, driver)
		}
	}
	return driver, nil
}

// storeDriver checks the driver of the counters or the sessions, and
// gives the default: database, or memory with a memory database.
func storeDriver(cfg Config, given StoreConfig, key, cacheKey, variable string, memory bool) (enums.StoreDriver, error) {
	driver := enums.StoreDriverDatabase
	if memory {
		driver = enums.StoreDriverMemory
	}
	if given.Driver != "" {
		parsed, ok := enums.ParseStoreDriver(string(given.Driver))
		switch {
		case !ok:
			return "", refuse(key, "%s must be one of %s, %s.", cfg.label(key), list(enums.StoreDrivers()), shown(string(given.Driver)))
		case parsed == enums.StoreDriverDatabase && memory && !cfg.fromEnv(key):
			return "", refuse(key, "%s database needs a database, but database.driver is memory: use memory or cache.", key)
		case parsed == enums.StoreDriverDatabase && memory:
			// A variable that cannot apply to a memory database is left
			// out, as one the configuration overrides.
		default:
			driver = parsed
		}
	}
	if driver == enums.StoreDriverCache && given.Cache == nil {
		note := ""
		if cfg.fromEnv(key) {
			note = " (" + variable + ")"
		}
		return "", refuse(cacheKey, "%s is required for driver cache%s: the app's contracts.Cache (a Redis adapter, storage/filecache).", cacheKey, note)
	}
	if driver != enums.StoreDriverCache && given.Cache != nil {
		return "", refuse(cacheKey, "%s goes with driver cache, not %s.", cacheKey, driver)
	}
	return driver, nil
}

// visitorFactory builds the visitor factory of trusted_proxies, or takes
// the app's own (Panel.Visitors), refusing both: they would be two
// sources of the client's address. A preset from the environment is left
// out beside the app's factory, as a variable the code overrides.
func visitorFactory(cfg Config) (*httpx.VisitorFactory, error) {
	tp := cfg.TrustedProxies
	preset := tp.Preset
	if cfg.Panel.Visitors != nil {
		if (preset != "" && !cfg.fromEnv(keyTrustedPreset)) || len(tp.Proxies) > 0 || tp.RangesDir != "" {
			return nil, refuse(keyPanelVisitors, "Panel.Visitors and trusted_proxies are two sources of the client's address: give one (Shieldon.Visitors is the one built, for the middleware and the panel).")
		}
		return checkTrustedEdge(cfg, cfg.Panel.Visitors)
	}
	var visitors *httpx.VisitorFactory
	var err error
	if preset == "" {
		visitors, err = httpx.NewVisitorFactory(tp.Proxies)
	} else {
		edge, unknown := enums.TrustedEdgeFromName(string(preset))
		if unknown != nil {
			return nil, refuse(keyTrustedPreset, "%s must be cloudflare, aws, google (or gcp) or azure, or empty for none, %s.", cfg.label(keyTrustedPreset), shown(string(preset)))
		}
		ranges := httpx.LoadEdgeRanges(edge, tp.RangesDir)
		visitors, err = httpx.ForEdge(edge, &ranges, tp.Proxies)
	}
	if err != nil {
		return nil, refuse(keyTrustedProxies, "%s: %v", keyTrustedProxies, err)
	}
	return checkTrustedEdge(cfg, visitors)
}

// checkTrustedEdge refuses a trusted edge given to the panel that the
// visitor factory does not read the client's address behind.
func checkTrustedEdge(cfg Config, visitors *httpx.VisitorFactory) (*httpx.VisitorFactory, error) {
	if given := cfg.Panel.Firewall.TrustedEdge; given != "" && given != visitors.Edge() {
		return nil, refuse(keyPanelFirewall, "Panel.Firewall.TrustedEdge is %s, but the client's address is read behind %s: set trusted_proxies.preset (%s) instead, and leave TrustedEdge empty.",
			given, orNone(string(visitors.Edge())), EnvTrustedProxyPreset)
	}
	return visitors, nil
}

func orNone(s string) string {
	if s == "" {
		return "no edge network"
	}
	return s
}

// panelOptions checks the panel's options: none without a secret key.
func panelOptions(cfg Config) (*PanelConfig, error) {
	p := cfg.Panel
	if p.SecretKey != "" && len(p.SecretKey) < panel.MinSecretKey {
		return nil, refuse(keyPanelSecretKey, "%s must be at least %d bytes: random, and kept out of the code.", cfg.label(keyPanelSecretKey), panel.MinSecretKey)
	}
	if p.Path != "" && strings.Trim(strings.TrimSpace(p.Path), "/") == "" {
		return nil, refuse(keyPanelPath, "%s must not be \"/\": the panel would take the site's home page and /api.", cfg.label(keyPanelPath))
	}
	if p.SessionMinutes < 0 {
		return nil, refuse(keyPanelSessionMinutes, "%s must be at least 1 (0 or unset: the default, 30), %d given.", cfg.label(keyPanelSessionMinutes), p.SessionMinutes)
	}
	if p.SecretKey == "" {
		return nil, nil
	}
	return &p, nil
}

func list[T ~string](cases []T) string {
	names := make([]string, len(cases))
	for i, c := range cases {
		names[i] = string(c)
	}
	return strings.Join(names, ", ")
}

// Migrate creates every table the configured stores need, the panel's
// included (sqlstore.NewSchema and panel.SQLSchema), and the indexes a
// newer version adds: idempotent, so it can run on each deploy. For
// driver file it makes the directory (mode 0700); for memory there is
// nothing to do.
func (s *Shieldon) Migrate(ctx context.Context) error {
	switch {
	case s.Database != nil:
		if err := sqlstore.NewSchema(s.Database).Create(ctx); err != nil {
			return err
		}
		return panel.SQLSchema(s.Database).Create(ctx)
	case s.Dir != "":
		return os.MkdirAll(s.Dir, 0o700)
	}
	return nil
}

// Tables returns the tables Migrate creates, with the prefix: none but
// for a SQL database.
func (s *Shieldon) Tables() []string {
	if s.Database == nil {
		return nil
	}
	var tables []string
	for _, table := range append(sqlstore.Tables(), panel.SQLTables()...) {
		tables = append(tables, s.Database.Prefix()+table)
	}
	return tables
}

// TemporaryBans returns temporary bans of seconds in the configured
// rules, on the configured clock (rules.NewTemporaryBans).
func (s *Shieldon) TemporaryBans(seconds int) (*rules.TemporaryBans, error) {
	return rules.NewTemporaryBans(s.Rules, s.Clock, seconds)
}

// Pipeline returns the pipeline the firewall runs: the catalog's, which
// reads the stored order and switches for each request
// (pipeline.Catalog.Pipeline).
func (s *Shieldon) Pipeline() *inspection.InspectionPipeline { return s.pipeline }

// Firewall returns a firewall running Pipeline, with temporary bans of
// DefaultBanSeconds and the bans the honeypot and the probes ask for
// (rules.RequestedBans) in the configured rules, counters and clock; opts
// come after, so shieldon.WithTemporaryBans(other) replaces the bans.
// Every firewall it returns runs the same stages, as the panel switches
// them.
func (s *Shieldon) Firewall(opts ...shieldon.Option) *shieldon.Firewall {
	// DefaultBanSeconds is valid.
	bans, _ := s.TemporaryBans(DefaultBanSeconds)
	requested := rules.NewRequestedBans(s.Rules, s.Clock, s.Counters, ipnet.DefaultIPv6Prefix)
	configured := []shieldon.Option{shieldon.WithClock(s.Clock), shieldon.WithTemporaryBans(bans), shieldon.WithRequestedBans(requested)}
	return shieldon.NewFirewall(s.pipeline, append(configured, opts...)...)
}

// Challenges returns what checks a solved CAPTCHA against the configured
// rules and starts the counts of Pipeline's stages over (the
// middleware's Options.Challenges).
func (s *Shieldon) Challenges(events contracts.EventDispatcher, logger *slog.Logger) *actions.ResolveChallenge {
	return actions.NewResolveChallenge(s.Rules, s.pipeline, events, logger)
}

// PanelOptions returns the panel's options: the configuration's panel
// section over the configured accounts, sessions, two-factor policy,
// counters and clock. Give them to panel.New, with any other option. It
// returns a *ConfigError when the configuration has no
// panel.secret_key.
func (s *Shieldon) PanelOptions() (panel.Options, error) {
	p := s.panel
	if p == nil {
		return panel.Options{}, refuse(keyPanelSecretKey,
			"panel.secret_key is required for the panel: at least %d random bytes (or %s).", panel.MinSecretKey, EnvPanelSecretKey)
	}
	audit := p.Audit
	if audit == nil {
		audit = s.Audit
	}
	firewall := p.Firewall
	if firewall.Rules == nil {
		firewall.Rules = s.Rules
	}
	if firewall.Logs == nil {
		firewall.Logs = s.Logs
	}
	if firewall.Settings == nil {
		firewall.Settings = s.Settings
	}
	if firewall.EdgeState == nil {
		firewall.EdgeState = s.EdgeState
	}
	firewall.Catalog = s.Catalog
	if dir := s.cfg.TrustedProxies.RangesDir; dir != "" && firewall.EdgeRanges == nil {
		firewall.EdgeRanges = func(_ context.Context, edge enums.TrustedEdge) httpx.ProxyRanges {
			return httpx.LoadEdgeRanges(edge, dir)
		}
	}
	firewall.Environment = s.under(firewall.Environment)
	return panel.Options{
		Path:            p.Path,
		SecretKey:       []byte(p.SecretKey),
		SessionLifetime: time.Duration(p.SessionMinutes) * time.Minute,
		CookieName:      p.CookieName,
		CookieSecure:    p.SecureCookie,
		AppName:         p.AppName,
		Locale:          p.Locale,
		Accounts:        s.Accounts,
		Sessions:        s.Sessions,
		Counters:        s.Counters,
		Visitors:        s.Visitors,
		Audit:           audit,
		TwoFactorPolicy: s.TwoFactorPolicy,
		Logo:            p.Logo,
		Hasher:          p.Hasher,
		Nonce:           p.Nonce,
		Firewall:        firewall,
		Clock:           s.Clock,
		Logger:          p.Logger,
	}, nil
}

// Panel returns the admin panel of PanelOptions (panel.New); mount it at
// its Path() and Path() + "/".
func (s *Shieldon) Panel() (*panel.Panel, error) {
	opts, err := s.PanelOptions()
	if err != nil {
		return nil, err
	}
	return panel.New(opts)
}
