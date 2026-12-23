package setup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/panel"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/cachestore"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

const secret = "0123456789abcdef0123456789abcdef"

var now = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

func build(t *testing.T, c Config) *Shieldon {
	t.Helper()
	if c.Clock == nil {
		c.Clock = clock.NewFrozen(now)
	}
	s, err := Build(c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func typeOf(v any) string { return reflect.TypeOf(v).String() }

// use runs every store once: what it wrote, it reads back.
func use(t *testing.T, s *Shieldon) {
	t.Helper()
	ctx := context.Background()
	rule, _ := rules.NewRule("192.0.2.1", enums.RuleTypeDeny, enums.ReasonManualBan, now, time.Time{}, 0, time.Time{})
	if err := s.Rules.Save(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if rule, err := s.Rules.Find(ctx, "192.0.2.1"); err != nil || rule == nil {
		t.Fatalf("rule %v, %v", rule, err)
	}
	entry, _ := logs.NewEntry("192.0.2.1", enums.ActionDeny, enums.ReasonManualBan, now)
	if err := s.Logs.Append(ctx, entry); err != nil {
		t.Fatal(err)
	}
	if err := s.Settings.Put(ctx, map[string]any{"filters.frequency.per_second": 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EdgeState.Syncs(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Counters.Increment(ctx, "c", 60); err != nil || n != 1 {
		t.Fatalf("counter %d, %v", n, err)
	}
	if _, err := s.Accounts.Insert(ctx, panel.Account{Username: "ada", Role: enums.RoleOwner, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.TwoFactorPolicy.SetRoles(ctx, []enums.Role{enums.RoleAdmin}, now); err != nil {
		t.Fatal(err)
	}
	if roles, err := s.TwoFactorPolicy.Roles(ctx); err != nil || !slices.Equal(roles, []enums.Role{enums.RoleAdmin}) {
		t.Fatalf("policy %v, %v", roles, err)
	}
	if err := s.Sessions.Save(ctx, "k", panel.Session{UserID: 1}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if got, found, err := s.Sessions.Load(ctx, "k"); err != nil || !found || got.UserID != 1 {
		t.Fatalf("session %+v, %v, %v", got, found, err)
	}
}

func stores(s *Shieldon) []string {
	return []string{typeOf(s.Rules), typeOf(s.Logs), typeOf(s.Settings), typeOf(s.EdgeState), typeOf(s.Counters),
		typeOf(s.Accounts), typeOf(s.TwoFactorPolicy), typeOf(s.Sessions)}
}

var inMemory = []string{"*storage.InMemoryRuleRepository", "*storage.InMemoryLogRepository", "*storage.InMemorySettingsRepository",
	"*storage.InMemoryEdgeStateRepository"}

func TestBuildsEverythingInMemory(t *testing.T) {
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}})
	want := append(slices.Clone(inMemory), "*storage.InMemoryCounterStore", "*panel.MemoryAccountStore", "*panel.MemoryTwoFactorPolicy", "*panel.MemorySessionStore")
	if got := stores(s); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	use(t, s)
	if err := s.Migrate(t.Context()); err != nil || s.Tables() != nil || s.Database != nil || s.Dir != "" {
		t.Fatalf("got %v, %v", err, s.Tables())
	}
	// The system clock by default.
	if s, _ := Build(Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}}); s.Clock != (clock.System{}) {
		t.Fatalf("clock %v", s.Clock)
	}
}

func TestBuildsTheFileDriver(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shieldon")
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile, Path: dir}})
	want := append(slices.Clone(inMemory), "*cachestore.CounterStore", "*panel.FileAccountStore", "*panel.FileTwoFactorPolicy", "*panel.CacheSessionStore")
	if got := stores(s); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	if err := s.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	use(t, s)
	for _, file := range []string{AccountsFile, TwoFactorPolicyFile, CacheDir} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	// What outlives the process: another Build reads it back.
	again := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile, Path: dir}})
	if a, found, _ := again.Accounts.FindByUsername(t.Context(), "ada"); !found || a.Role != enums.RoleOwner {
		t.Fatalf("got %+v", a)
	}
	if n, _ := again.Counters.Get(t.Context(), "c"); n != 1 {
		t.Fatalf("counter %d", n)
	}
	if _, found, _ := again.Sessions.Load(t.Context(), "k"); !found {
		t.Fatal("no session")
	}
	// Without the file cache, none is made; Migrate makes the directory.
	bare := filepath.Join(t.TempDir(), "bare")
	s = build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile, Path: bare},
		Counters: StoreConfig{Driver: enums.StoreDriverMemory}, Panel: PanelConfig{Sessions: StoreConfig{Driver: enums.StoreDriverMemory}}})
	if _, err := os.Stat(bare); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v", err)
	}
	if err := s.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(bare); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("got %v, %v", info, err)
	}
	// A directory that cannot be made.
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, nil, 0o600)
	_, err := Build(Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile, Path: filepath.Join(blocker, "dir")}})
	if err == nil || !strings.Contains(err.Error(), "setup: database.path: ") {
		t.Fatalf("got %v", err)
	}
	s = build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverFile, Path: filepath.Join(blocker, "dir")},
		Counters: StoreConfig{Driver: enums.StoreDriverMemory}, Panel: PanelConfig{Sessions: StoreConfig{Driver: enums.StoreDriverMemory}}})
	if err := s.Migrate(t.Context()); err == nil {
		t.Fatal("no error")
	}
}

// sqliteConfig is a configuration over a fresh SQLite file.
func sqliteConfig(t *testing.T) Config {
	db, _ := sqltest.OpenSQLite(t)
	return Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverSQLite, Connection: db}}
}

var inSQL = []string{"*sqlstore.RuleRepository", "*sqlstore.LogRepository", "*sqlstore.SettingsRepository", "*sqlstore.EdgeStateRepository",
	"*sqlstore.CounterStore", "*panel.SQLAccountStore", "*panel.SQLTwoFactorPolicy", "*panel.SQLSessionStore"}

var allTables = []string{"rules", "logs", "settings", "counters", "pool_members", "edge_syncs", "edge_entries", "panel_users", "panel_sessions", "panel_files", "panel_audit"}

func prefixed(prefix string) []string {
	out := make([]string, len(allTables))
	for i, table := range allTables {
		out[i] = prefix + table
	}
	return out
}

func TestBuildsTheSQLStores(t *testing.T) {
	c := sqliteConfig(t)
	s := build(t, c)
	if got := stores(s); !slices.Equal(got, inSQL) {
		t.Fatalf("got %q", got)
	}
	if s.Database.Dialect() != enums.DialectSQLite || s.Database.Prefix() != sqlstore.DefaultPrefix || s.Database.DB() != c.Database.Connection {
		t.Fatalf("got %+v", s.Database)
	}
	if !slices.Equal(s.Tables(), prefixed("shieldon_")) {
		t.Fatalf("tables %q", s.Tables())
	}
	// Twice: idempotent.
	for range 2 {
		if err := s.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	use(t, s)
	// Another prefix, none at all.
	for _, prefix := range []string{"app_", ""} {
		c := sqliteConfig(t)
		c.Database.Prefix = &prefix
		s := build(t, c)
		if err := s.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		use(t, s)
		if !slices.Equal(s.Tables(), prefixed(prefix)) {
			t.Fatalf("tables %q", s.Tables())
		}
	}
}

// Migrate's statements on MySQL and PostgreSQL, which SQLite cannot run:
// the firewall's tables, then the panel's.
func TestMigratesMySQLAndPostgreSQL(t *testing.T) {
	for _, dbDriver := range []enums.DatabaseDriver{enums.DatabaseDriverMySQL, enums.DatabaseDriverPostgreSQL} {
		s := &sqltest.Scripted{Answer: func(query string, _ []driver.NamedValue) (*sqltest.Result, error) {
			return sqltest.One(int64(1)), nil
		}}
		built := build(t, Config{Database: DatabaseConfig{Driver: dbDriver, Connection: sqltest.OpenScripted(t, s)}})
		if got := stores(built); !slices.Equal(got, inSQL) {
			t.Fatalf("got %q", got)
		}
		if err := built.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		dialect, _ := dbDriver.Dialect()
		want := slices.Concat(sqlstore.NewSchema(built.Database).Statements(), panel.SQLSchema(built.Database).Statements())
		var got []string
		for _, statement := range s.Statements() {
			if strings.HasPrefix(statement, "CREATE") {
				got = append(got, statement)
			}
		}
		if !slices.Equal(got, want) || built.Database.Dialect() != dialect {
			t.Fatalf("%s: statements %q", dbDriver, got)
		}
	}
	// A failing statement stops it, the firewall's or the panel's.
	for _, failAt := range []string{"shieldon_rules", "shieldon_panel_users"} {
		s := &sqltest.Scripted{Answer: func(query string, _ []driver.NamedValue) (*sqltest.Result, error) {
			if strings.Contains(query, failAt) {
				return nil, errors.New("refused")
			}
			return sqltest.One(int64(1)), nil
		}}
		built := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverPostgreSQL, Connection: sqltest.OpenScripted(t, s)}})
		if err := built.Migrate(t.Context()); err == nil {
			t.Fatalf("%s: no error", failAt)
		}
	}
}

// The counters and the sessions in a cache of the app's (a Redis adapter
// in production), or in memory, over any database.
func TestKeepsTheCountersAndSessionsWhereTheyAreConfigured(t *testing.T) {
	cache := fakes.NewArrayCache()
	c := sqliteConfig(t)
	c.Counters = StoreConfig{Driver: enums.StoreDriverCache, Cache: cache}
	c.Panel.Sessions = StoreConfig{Driver: enums.StoreDriverCache, Cache: cache}
	s := build(t, c)
	if typeOf(s.Counters) != "*cachestore.CounterStore" || typeOf(s.Sessions) != "*panel.CacheSessionStore" {
		t.Fatalf("got %q", stores(s))
	}
	if err := s.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	use(t, s)
	if len(cache.Keys) != 2 || !strings.HasPrefix(cache.Keys[0], cachestore.DefaultPrefix) || !strings.HasPrefix(cache.Keys[1], "shieldon-panel-session:") {
		t.Fatalf("keys %q", cache.Keys)
	}
	for _, driver := range []enums.DatabaseDriver{enums.DatabaseDriverMemory, enums.DatabaseDriverFile} {
		cache := fakes.NewArrayCache()
		s := build(t, Config{Database: DatabaseConfig{Driver: driver, Path: map[bool]string{true: t.TempDir()}[driver == enums.DatabaseDriverFile]},
			Counters: StoreConfig{Driver: enums.StoreDriverCache, Cache: cache}, Panel: PanelConfig{Sessions: StoreConfig{Driver: enums.StoreDriverCache, Cache: cache}}})
		use(t, s)
		if len(cache.Values) != 2 {
			t.Fatalf("%s: %q", driver, cache.Keys)
		}
	}
	c = sqliteConfig(t)
	c.Counters.Driver, c.Panel.Sessions.Driver = enums.StoreDriverMemory, enums.StoreDriverMemory
	s = build(t, c)
	if typeOf(s.Counters) != "*storage.InMemoryCounterStore" || typeOf(s.Sessions) != "*panel.MemorySessionStore" {
		t.Fatalf("got %q", stores(s))
	}
}

// Every refusal names the key, and the variable it came from.
func TestRefusesAConfigurationNamingTheKey(t *testing.T) {
	conn := &sql.DB{}
	cache := fakes.NewArrayCache()
	short, bad, slash, prefix := "short", "1bad", "/", "app_"
	for _, c := range []struct {
		name      string
		config    Config
		vars      map[string]string
		key, want string
	}{
		{"no driver", Config{}, nil, keyDatabaseDriver, "database.driver is required: memory, sqlite, mysql, pgsql or file (or SHIELDON_DB_DRIVER)."},
		{"unknown driver", Config{Database: DatabaseConfig{Driver: "sqlite3"}}, nil, keyDatabaseDriver,
			`database.driver must be one of memory, sqlite, mysql, pgsql, file, "sqlite3" given.`},
		{"unknown driver from env", Config{}, map[string]string{EnvDatabaseDriver: "postgres"}, keyDatabaseDriver,
			`SHIELDON_DB_DRIVER (database.driver) must be one of memory, sqlite, mysql, pgsql, file, "postgres" given.`},
		{"memory with a path", Config{}, map[string]string{EnvDatabaseDriver: "memory", EnvDatabasePath: "/srv"}, keyDatabasePath,
			"SHIELDON_DB_PATH (database.path) has no use with driver memory (SHIELDON_DB_DRIVER): everything is kept in this process."},
		{"memory with a connection", Config{Database: DatabaseConfig{Driver: "memory", Connection: conn}}, nil, keyDatabaseConnection,
			"database.connection has no use with driver memory: everything is kept in this process."},
		{"file without a path", Config{Database: DatabaseConfig{Driver: "file"}}, nil, keyDatabasePath,
			"database.path is required for driver file: the directory the files are kept in (or SHIELDON_DB_PATH)."},
		{"file with a connection", Config{Database: DatabaseConfig{Driver: "file", Path: "/srv", Connection: conn}}, nil, keyDatabaseConnection,
			"database.connection goes with driver sqlite, mysql or pgsql, not file."},
		{"mysql without a connection", Config{Database: DatabaseConfig{Driver: "mysql"}}, nil, keyDatabaseConnection,
			"database.connection is required for driver mysql: the app's *sql.DB"},
		{"pgsql without a connection, from env", Config{}, map[string]string{EnvDatabaseDriver: "pgsql"}, keyDatabaseConnection,
			"database.connection is required for driver pgsql (SHIELDON_DB_DRIVER): "},
		{"sqlite with a path", Config{Database: DatabaseConfig{Driver: "sqlite", Path: "/srv/db.sqlite", Connection: conn}}, nil, keyDatabasePath,
			"database.path goes with driver file, not sqlite: open the database with the app's driver and give it as database.connection."},
		{"a bad prefix", Config{Database: DatabaseConfig{Driver: "memory", Prefix: &bad}}, nil, keyDatabasePrefix,
			`database.prefix must be empty or up to 32 letters, digits and underscores not starting with a digit, "1bad" given.`},
		{"a bad prefix from env", Config{Database: DatabaseConfig{Driver: "memory"}}, map[string]string{EnvDatabasePrefix: "a;drop"}, keyDatabasePrefix,
			"SHIELDON_DB_PREFIX (database.prefix) must be empty or up to 32 letters, digits and underscores not starting with a digit, the value given is not shown"},
		{"unknown counters", Config{Database: DatabaseConfig{Driver: "memory"}, Counters: StoreConfig{Driver: "redis"}}, nil, keyCountersDriver,
			`counters.driver must be one of database, cache, memory, "redis" given.`},
		{"database counters without a database", Config{Database: DatabaseConfig{Driver: "memory"}, Counters: StoreConfig{Driver: "database"}}, nil,
			keyCountersDriver, "counters.driver database needs a database, but database.driver is memory: use memory or cache."},
		{"cache counters without a cache", Config{Database: DatabaseConfig{Driver: "memory"}, Counters: StoreConfig{Driver: "cache"}}, nil,
			keyCountersCache, "counters.cache is required for driver cache: the app's contracts.Cache (a Redis adapter, storage/filecache)."},
		{"cache sessions from env without a cache", Config{Database: DatabaseConfig{Driver: "memory"}}, map[string]string{EnvPanelSessionsDriver: "cache"},
			keySessionsCache, "panel.sessions.cache is required for driver cache (SHIELDON_PANEL_SESSIONS_DRIVER): "},
		{"a cache of no use", Config{Database: DatabaseConfig{Driver: "memory"}, Panel: PanelConfig{Sessions: StoreConfig{Cache: cache}}}, nil,
			keySessionsCache, "panel.sessions.cache goes with driver cache, not memory."},
		{"a short secret key", Config{Database: DatabaseConfig{Driver: "memory"}, Panel: PanelConfig{SecretKey: short}}, nil, keyPanelSecretKey,
			"panel.secret_key must be at least 32 bytes: random, and kept out of the code."},
		{"a short secret key from env", Config{Database: DatabaseConfig{Driver: "memory"}}, map[string]string{EnvPanelSecretKey: short}, keyPanelSecretKey,
			"SHIELDON_PANEL_SECRET_KEY (panel.secret_key) must be at least 32 bytes"},
		{"the panel at /", Config{Database: DatabaseConfig{Driver: "memory"}, Panel: PanelConfig{Path: slash}}, nil, keyPanelPath,
			`panel.path must not be "/": the panel would take the site's home page and /api.`},
		{"no minutes", Config{Database: DatabaseConfig{Driver: "memory"}, Panel: PanelConfig{SessionMinutes: -5}}, nil, keyPanelSessionMinutes,
			"panel.session_minutes must be at least 1 (0 or unset: the default, 30), -5 given."},
		{"a path without a driver", Config{Database: DatabaseConfig{Path: "/srv"}}, map[string]string{EnvDatabaseDriver: "file"}, keyDatabaseDriver,
			"database.driver is required beside database.path: memory, sqlite, mysql, pgsql or file, set where database.path is (SHIELDON_DB_DRIVER is not read when the configuration says where the database is)."},
		{"a connection without a driver", Config{Database: DatabaseConfig{Connection: conn}}, map[string]string{EnvDatabaseDriver: "mysql"}, keyDatabaseDriver,
			"database.driver is required beside database.connection: memory, sqlite, mysql, pgsql or file, set where database.connection is"},
		{"a path from env without a driver", Config{}, map[string]string{EnvDatabasePath: "/srv"}, keyDatabaseDriver,
			"database.driver is required: memory, sqlite, mysql, pgsql or file (or SHIELDON_DB_DRIVER)."},
		{"a prefix with memory", Config{Database: DatabaseConfig{Driver: "memory", Prefix: &prefix}}, nil, keyDatabasePrefix,
			"database.prefix has no use with driver memory: it is the SQL tables' prefix."},
		{"a prefix with file, both from env", Config{}, map[string]string{EnvDatabaseDriver: "file", EnvDatabasePath: "/srv", EnvDatabasePrefix: "app_"}, keyDatabasePrefix,
			"SHIELDON_DB_PREFIX (database.prefix) has no use with driver file: it is the SQL tables' prefix."},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := c.config.WithEnv(env(c.vars))
			if err != nil {
				t.Fatal(err)
			}
			_, err = Build(cfg)
			refused(t, err, c.key, c.want)
		})
	}
}

// A variable that cannot apply to a memory database (counters or
// sessions in the database) is left out, as one the configuration
// overrides.
func TestLeavesOutADatabaseVariableOverAMemoryDatabase(t *testing.T) {
	cfg, _ := Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}}.WithEnv(env(map[string]string{
		EnvCountersDriver: "database", EnvPanelSessionsDriver: "database",
	}))
	s := build(t, cfg)
	if typeOf(s.Counters) != "*storage.InMemoryCounterStore" || typeOf(s.Sessions) != "*panel.MemorySessionStore" {
		t.Fatalf("got %q", stores(s))
	}
}

// SHIELDON_DB_PREFIX, set for the deploy's SQL databases, is left out
// under a configuration whose driver has no tables.
func TestLeavesOutThePrefixVariableWithoutTables(t *testing.T) {
	for _, driver := range []enums.DatabaseDriver{enums.DatabaseDriverMemory, enums.DatabaseDriverFile} {
		cfg, _ := Config{Database: DatabaseConfig{Driver: driver, Path: map[bool]string{true: t.TempDir()}[driver == enums.DatabaseDriverFile]}}.
			WithEnv(env(map[string]string{EnvDatabasePrefix: "app_"}))
		if s := build(t, cfg); s.Database != nil || s.Tables() != nil {
			t.Fatalf("%s: got %v", driver, s.Tables())
		}
	}
}

// challenge is a stage that challenges every visitor.
type challenge struct{}

func (challenge) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return inspection.Challenge(enums.ReasonSecondlyLimit, "", nil), nil
}

func TestBuildsTheFirewallPieces(t *testing.T) {
	ctx := context.Background()
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Firewall: FirewallConfig{Stages: []pipeline.Spec{pipeline.Instance(challenge{})}}})
	visitor, _ := inspection.NewVisitor(inspection.VisitorParams{IP: "203.0.113.9"})
	if _, err := s.Firewall().Inspect(ctx, visitor); err != nil {
		t.Fatal(err)
	}
	rule, _ := s.Rules.Find(ctx, "203.0.113.9")
	if rule == nil || rule.Type() != enums.RuleTypeTemporaryDeny || !rule.ExpiresAt().Equal(now.Add(DefaultBanSeconds*time.Second)) {
		t.Fatalf("rule %+v", rule)
	}
	// Options after the configured ones win.
	bans, err := s.TemporaryBans(60)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := inspection.NewVisitor(inspection.VisitorParams{IP: "203.0.113.10"})
	if _, err := s.Firewall(shieldon.WithTemporaryBans(bans)).Inspect(ctx, other); err != nil {
		t.Fatal(err)
	}
	if rule, _ := s.Rules.Find(ctx, "203.0.113.10"); rule == nil || !rule.ExpiresAt().Equal(now.Add(time.Minute)) {
		t.Fatalf("rule %+v", rule)
	}
	if _, err := s.TemporaryBans(0); err == nil {
		t.Fatal("no error")
	}
	var _ *actions.ResolveChallenge = s.Challenges(nil, nil)
	if !s.Pipeline().Resolved() {
		t.Fatal("a pipeline of its own")
	}
	if _, err := Build(Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Firewall: FirewallConfig{Stages: []pipeline.Spec{pipeline.Builtin("nope")}}}); err == nil ||
		!strings.Contains(err.Error(), `firewall: Stages[0]: "nope" is not a built-in stage.`) {
		t.Fatalf("got %v", err)
	}
}

func TestBuildsThePanel(t *testing.T) {
	s := build(t, Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}})
	_, err := s.PanelOptions()
	refused(t, err, keyPanelSecretKey, "panel.secret_key is required for the panel: at least 32 random bytes (or SHIELDON_PANEL_SECRET_KEY).")
	if _, err := s.Panel(); err == nil {
		t.Fatal("a panel without a secret key")
	}
	c := sqliteConfig(t)
	c.Panel = PanelConfig{Path: "/admin", SecretKey: secret, SessionMinutes: 45, SecureCookie: true, CookieName: "sid", AppName: "Shop", Locale: "fr"}
	s = build(t, c)
	opts, err := s.PanelOptions()
	if err != nil {
		t.Fatal(err)
	}
	if opts.Path != "/admin" || string(opts.SecretKey) != secret || opts.SessionLifetime != 45*time.Minute || !opts.CookieSecure || opts.CookieName != "sid" ||
		opts.AppName != "Shop" || opts.Locale != "fr" || opts.Accounts != s.Accounts || opts.Sessions != s.Sessions || opts.Counters != s.Counters ||
		opts.TwoFactorPolicy != s.TwoFactorPolicy || opts.Clock != s.Clock {
		t.Fatalf("got %+v", opts)
	}
	p, err := s.Panel()
	if err != nil || p.Path() != "/admin" {
		t.Fatalf("got %v, %v", p, err)
	}
}

// realDatabases are the databases the environment names, each opened
// once for the test binary (scripts/sql-databases.sh links the drivers).
var realDatabases = sync.OnceValue(func() map[enums.DatabaseDriver]*sql.DB {
	out := map[enums.DatabaseDriver]*sql.DB{}
	for driver, env := range map[enums.DatabaseDriver][2]string{
		enums.DatabaseDriverMySQL:      {"SHIELDON_TEST_MYSQL_DSN", "mysql"},
		enums.DatabaseDriverPostgreSQL: {"SHIELDON_TEST_PGSQL_DSN", "pgx"},
	} {
		dsn := os.Getenv(env[0])
		if dsn == "" {
			continue
		}
		if !slices.Contains(sql.Drivers(), env[1]) {
			panic(env[0] + " is set, but no " + env[1] + " driver is linked in: run scripts/sql-databases.sh")
		}
		db, err := sql.Open(env[1], dsn)
		if err != nil {
			panic(err)
		}
		out[driver] = db
	}
	return out
})

// The configuration over real MySQL and PostgreSQL, with the app's
// connection: Migrate creates every table, twice, and every store works.
func TestBuildsTheSQLStoresOnRealDatabases(t *testing.T) {
	if len(realDatabases()) == 0 {
		t.Skip("set SHIELDON_TEST_MYSQL_DSN or SHIELDON_TEST_PGSQL_DSN (scripts/sql-databases.sh)")
	}
	for driver, db := range realDatabases() {
		t.Run(string(driver), func(t *testing.T) {
			b := make([]byte, 4)
			_, _ = rand.Read(b)
			prefix := "t" + hex.EncodeToString(b) + "_"
			s := build(t, Config{Database: DatabaseConfig{Driver: driver, Connection: db, Prefix: &prefix}})
			t.Cleanup(func() {
				_ = panel.SQLSchema(s.Database).Drop(context.Background())
				_ = sqlstore.NewSchema(s.Database).Drop(context.Background())
			})
			for range 2 {
				if err := s.Migrate(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			use(t, s)
		})
	}
}
