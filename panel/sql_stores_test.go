package panel

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// The SQL stores run on SQLite through the sqlite3 shell (internal/sqltest),
// as the dialect sqlite and as pgsql: PostgreSQL's statements ($n
// placeholders, ON CONFLICT upserts) are SQLite's too, over tables the
// SQLite schema created; the PostgreSQL and MySQL schemas and MySQL's
// statements are checked as text. With a driver linked in and a database
// named, they run on real MySQL and PostgreSQL as well:
//
//	SHIELDON_TEST_MYSQL_DSN  a go-sql-driver/mysql DSN ("mysql" driver)
//	SHIELDON_TEST_PGSQL_DSN  a pgx DSN ("pgx" driver)
//
// The module takes no dependencies, so its own test binary has neither
// driver: scripts/sql-databases.sh runs these tests in a copy of the
// module that adds them.

const sqlTestPrefix = "t_"

// sqlBackend opens a fresh, empty Database with the panel's tables.
type sqlBackend struct {
	name string
	open func(t testing.TB) *sqlstore.Database
}

// onSQLite returns a Database of dialect over a fresh SQLite file whose
// tables the SQLite schema created.
func onSQLite(t testing.TB, dialect enums.Dialect) *sqlstore.Database {
	t.Helper()
	db, _ := sqltest.OpenSQLite(t)
	return withTables(t, db, enums.DialectSQLite, dialect, sqlTestPrefix)
}

// withTables creates the panel's tables and the firewall's in db as
// schemaDialect writes them, and returns a Database of dialect over them.
func withTables(t testing.TB, db *sql.DB, schemaDialect, dialect enums.Dialect, prefix string) *sqlstore.Database {
	t.Helper()
	schemaDB, err := sqlstore.NewDatabase(db, schemaDialect, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if err := SQLSchema(schemaDB).Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := sqlstore.NewSchema(schemaDB).Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	d, err := sqlstore.NewDatabase(db, dialect, prefix)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// realDatabases are the databases the environment names, each opened
// once for the test binary.
var realDatabases = sync.OnceValue(func() map[enums.Dialect]*sql.DB {
	out := map[enums.Dialect]*sql.DB{}
	for dialect, env := range map[enums.Dialect][2]string{
		enums.DialectMySQL:      {"SHIELDON_TEST_MYSQL_DSN", "mysql"},
		enums.DialectPostgreSQL: {"SHIELDON_TEST_PGSQL_DSN", "pgx"},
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
		out[dialect] = db
	}
	return out
})

// sqlBackends are SQLite as sqlite and as pgsql, and the real databases
// the environment names. A real database gets tables of a prefix of its
// own for each store, dropped after the test.
func sqlBackends() []sqlBackend {
	backends := []sqlBackend{
		{"sqlite", func(t testing.TB) *sqlstore.Database { return onSQLite(t, enums.DialectSQLite) }},
		{"pgsql statements on sqlite", func(t testing.TB) *sqlstore.Database { return onSQLite(t, enums.DialectPostgreSQL) }},
	}
	for _, dialect := range []enums.Dialect{enums.DialectMySQL, enums.DialectPostgreSQL} {
		db, found := realDatabases()[dialect]
		if !found {
			continue
		}
		backends = append(backends, sqlBackend{"real " + string(dialect), func(t testing.TB) *sqlstore.Database {
			b := make([]byte, 4)
			_, _ = rand.Read(b)
			d := withTables(t, db, dialect, dialect, "t"+hex.EncodeToString(b)+"_")
			t.Cleanup(func() {
				if err := SQLSchema(d).Drop(context.Background()); err != nil {
					t.Errorf("drop: %v", err)
				}
				if err := sqlstore.NewSchema(d).Drop(context.Background()); err != nil {
					t.Errorf("drop: %v", err)
				}
			})
			return d
		}})
	}
	return backends
}

// sqlStores are the SQL stores over SQLite, for a fixture.
func sqlStores(t testing.TB, c *clock.Frozen) stores {
	return sqlStoresOn(onSQLite(t, enums.DialectSQLite), c)
}

// sqlStoresOn are the SQL stores on d: the panel's and the firewall's.
func sqlStoresOn(d *sqlstore.Database, c *clock.Frozen) stores {
	return stores{
		accounts: NewSQLAccountStore(d),
		sessions: NewSQLSessionStore(d, c.Now),
		audit:    NewSQLAuditStore(d),
		firewall: Firewall{
			Rules:     sqlstore.NewRuleRepository(d, c),
			Logs:      sqlstore.NewLogRepository(d),
			Settings:  sqlstore.NewSettingsRepository(d),
			EdgeState: sqlstore.NewEdgeStateRepository(d),
		},
	}
}

func TestSQLAccountStore(t *testing.T) {
	for _, b := range sqlBackends() {
		t.Run(b.name, func(t *testing.T) {
			accountStoreSuite(t, func(t *testing.T) AccountStore { return NewSQLAccountStore(b.open(t)) })
		})
	}
}

func TestSQLSessionStore(t *testing.T) {
	for _, b := range sqlBackends() {
		t.Run(b.name, func(t *testing.T) {
			sessionStoreSuite(t, func(t *testing.T, c *clock.Frozen) SessionStore { return NewSQLSessionStore(b.open(t), c.Now) })
		})
	}
	if NewSQLSessionStore(onSQLite(t, enums.DialectSQLite), nil).now == nil {
		t.Fatal("no clock")
	}
}

func TestSQLTwoFactorPolicy(t *testing.T) {
	for _, b := range sqlBackends() {
		t.Run(b.name, func(t *testing.T) {
			twoFactorPolicySuite(t, func(t *testing.T) TwoFactorPolicy { return NewSQLTwoFactorPolicy(b.open(t)) })
		})
	}
}

// The policy's row is PHP's and shieldon.js's: panel.two-factor-policy,
// application/json, the roles' values as a JSON list. A row whose content
// is not a list is no role.
func TestTheSQLTwoFactorPolicyRow(t *testing.T) {
	ctx := context.Background()
	d := onSQLite(t, enums.DialectSQLite)
	p := NewSQLTwoFactorPolicy(d)
	if err := p.SetRoles(ctx, []enums.Role{enums.RoleAdmin, enums.RoleOwner}, seedNow); err != nil {
		t.Fatal(err)
	}
	rows, err := d.DB().QueryContext(ctx, "SELECT name, type, content, updated_at FROM t_panel_files")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var name, kind, content string
		var updated int64
		_ = rows.Scan(&name, &kind, &content, &updated)
		got = append(got, fmt.Sprint(name, " ", kind, " ", content, " ", updated))
	}
	_ = rows.Close()
	if want := fmt.Sprintf("panel.two-factor-policy application/json [\"owner\",\"admin\"] %d", seedNow.Unix()); len(got) != 1 || got[0] != want {
		t.Fatalf("the rows are %q", got)
	}
	for _, damaged := range []string{"not json", `{"admin": true}`, `"admin"`, `[7, null]`} {
		if _, err := d.DB().ExecContext(ctx, "UPDATE t_panel_files SET content = ?", damaged); err != nil {
			t.Fatal(err)
		}
		if roles, err := p.Roles(ctx); err != nil || len(roles) != 0 {
			t.Fatalf("%s: got %v, %v", damaged, roles, err)
		}
	}
	// As shieldon.js reads the row: the known roles of the list stay,
	// whatever else it holds.
	if _, err := d.DB().ExecContext(ctx, "UPDATE t_panel_files SET content = ?", `["viewer", 7, "admin", "root", {"owner": 1}]`); err != nil {
		t.Fatal(err)
	}
	if roles, err := p.Roles(ctx); err != nil || fmt.Sprint(roles) != "[admin viewer]" {
		t.Fatalf("got %v, %v", roles, err)
	}
}

// The cases on the real databases the environment names.
func TestReplaysTheCasesOnRealDatabases(t *testing.T) {
	backends := sqlBackends()[2:]
	if len(backends) == 0 {
		t.Skip("set SHIELDON_TEST_MYSQL_DSN or SHIELDON_TEST_PGSQL_DSN (scripts/sql-databases.sh)")
	}
	for _, b := range backends {
		t.Run(b.name, func(t *testing.T) {
			replayCases(t, func(t testing.TB, c *clock.Frozen) stores { return sqlStoresOn(b.open(t), c) })
		})
	}
}

// Two servers creating one username at once store it once: the unique
// index refuses the second, which is ErrUsernameTaken.
func TestTheUniqueIndexRefusesAUsernameCreatedMeanwhile(t *testing.T) {
	for _, b := range sqlBackends() {
		t.Run(b.name, func(t *testing.T) {
			ctx := context.Background()
			d := b.open(t)
			store := NewSQLAccountStore(d)
			// The other server's insert lands between this one's lookup
			// and its insert.
			if _, err := NewSQLAccountStore(d).Insert(ctx, Account{Username: "ada"}); err != nil {
				t.Fatal(err)
			}
			if _, err := store.insert(ctx, Account{Username: "Ada"}, "ada"); !errors.Is(err, ErrUsernameTaken) {
				t.Fatalf("got %v", err)
			}
			if all, _ := store.All(ctx); len(all) != 1 {
				t.Fatalf("got %+v", all)
			}
			// In a transaction of the caller's too: the refusal does not
			// abort it (PostgreSQL would), and the next statements run.
			tx, err := d.DB().BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			inTx := NewSQLAccountStore(d.WithTx(tx))
			if _, err := inTx.insert(ctx, Account{Username: "Ada"}, "ada"); !errors.Is(err, ErrUsernameTaken) {
				_ = tx.Rollback()
				t.Fatalf("in a transaction: got %v", err)
			}
			if _, err := inTx.Insert(ctx, Account{Username: "bob"}); err != nil {
				_ = tx.Rollback()
				t.Fatalf("after the refusal: %v", err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if all, _ := store.All(ctx); len(all) != 2 {
				t.Fatalf("got %+v", all)
			}
			const servers = 8
			var wg sync.WaitGroup
			results := make(chan error, servers)
			for range servers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, err := store.Insert(ctx, Account{Username: "vera"})
					results <- err
				}()
			}
			wg.Wait()
			close(results)
			created := 0
			for err := range results {
				switch {
				case err == nil:
					created++
				case !errors.Is(err, ErrUsernameTaken):
					t.Errorf("got %v", err)
				}
			}
			if created != 1 {
				t.Fatalf("created %d", created)
			}
			if all, _ := store.All(ctx); len(all) != 3 {
				t.Fatalf("got %+v", all)
			}
		})
	}
}

// The panel's tables are the TypeScript port's (shieldon.js
// PanelSqlSchema: panel_users, panel_sessions, panel_files and panel_audit, statement for
// statement), with the PHP package's shieldon_users columns.
func TestTheSQLSchemaIsThePorts(t *testing.T) {
	var got strings.Builder
	for _, dialect := range enums.Dialects() {
		db, _ := sqlstore.NewDatabase(nil, dialect, sqlstore.DefaultPrefix)
		for _, statement := range SQLSchema(db).Statements() {
			fmt.Fprintf(&got, "%s:\n%s\n\n", dialect, statement)
		}
	}
	want, err := os.ReadFile("testdata/sql-schema.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("the statements are\n%s", got.String())
	}

	// Create is idempotent, and Drop drops the tables.
	d := onSQLite(t, enums.DialectSQLite)
	schema := SQLSchema(d)
	if err := schema.Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := schema.Drop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSQLAccountStore(d).All(t.Context()); err == nil {
		t.Fatal("the table is still there")
	}
}

// The rows as the stores write them: the username in lower case, the
// lists as JSON, NULL for what is not set; a session under its key, the
// account signed in (NULL for a guest), when it was saved and expires.
func TestTheSQLRows(t *testing.T) {
	ctx := context.Background()
	d := onSQLite(t, enums.DialectSQLite)
	users, sessionsT := quoted(d, usersTable), quoted(d, sessionsTable)
	store := NewSQLAccountStore(d)
	at := seedNow.Add(-time.Hour)
	if _, err := store.Insert(ctx, Account{Username: "Ada", Name: "Ada", Role: enums.RoleAdmin, Permissions: []string{"rules:view", "logs:view"},
		PasswordHash: "h", TwoFactor: TwoFactor{RecoveryCodes: []string{"c1"}}, CreatedAt: at, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	rows, _ := d.Query(ctx, "SELECT username, permissions, two_factor_secret IS NULL, two_factor_recovery_codes, two_factor_last_step IS NULL, "+
		"last_login_at IS NULL, last_login_ip IS NULL, created_at FROM "+users)
	type userRow struct {
		username, permissions, codes    string
		noSecret, noStep, noLogin, noIP bool
		created                         int64
	}
	got, err := scanAll(rows, func(rows *sql.Rows) (r userRow, err error) {
		return r, rows.Scan(&r.username, &r.permissions, &r.noSecret, &r.codes, &r.noStep, &r.noLogin, &r.noIP, &r.created)
	})
	want := []userRow{{"ada", `["rules:view","logs:view"]`, `["c1"]`, true, true, true, true, at.Unix()}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}

	clk := clock.NewFrozen(seedNow)
	sessions := NewSQLSessionStore(d, clk.Now)
	key, guest := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	_ = sessions.Save(ctx, key, Session{CSRFToken: "t", UserID: 7}, time.Hour)
	_ = sessions.Save(ctx, guest, Session{CSRFToken: "u"}, time.Minute)
	rows, _ = d.Query(ctx, "SELECT id, COALESCE(account_id, -1), data, last_seen_at, expires_at FROM "+sessionsT+" ORDER BY id")
	type sessionRow struct {
		id            string
		account       int64
		data          string
		seen, expires int64
	}
	stored, err := scanAll(rows, func(rows *sql.Rows) (r sessionRow, err error) {
		return r, rows.Scan(&r.id, &r.account, &r.data, &r.seen, &r.expires)
	})
	if err != nil || len(stored) != 2 || stored[0].id != key || stored[0].account != 7 || stored[1].account != -1 ||
		stored[0].seen != seedNow.Unix() || stored[0].expires != seedNow.Add(time.Hour).Unix() || !strings.Contains(stored[0].data, `"CSRFToken":"t"`) {
		t.Fatalf("got %+v, %v", stored, err)
	}
}

// What the stores read leniently: a role this version does not know is
// a Viewer's, lists that are not JSON lists of strings are none, data
// that is not a session is no session.
func TestTheSQLStoresReadDamagedRows(t *testing.T) {
	ctx := context.Background()
	d := onSQLite(t, enums.DialectSQLite)
	users := quoted(d, usersTable)
	if _, err := d.Exec(ctx, "INSERT INTO "+users+" (username, name, password, role, permissions, two_factor_recovery_codes, created_at, updated_at) "+
		"VALUES ('old', 'Old', 'h', 'auditor', '{', '[1]', 0, 0)"); err != nil {
		t.Fatal(err)
	}
	a, found, err := NewSQLAccountStore(d).FindByUsername(ctx, "OLD")
	if err != nil || !found || a.Role != enums.RoleViewer || a.Permissions == nil || len(a.Permissions) != 0 || a.TwoFactor.RecoveryCodes != nil {
		t.Fatalf("got %+v, %v, %v", a, found, err)
	}
	// A value the columns' types do not hold is the driver's error.
	if _, err := d.Exec(ctx, "UPDATE "+users+" SET created_at = 'soon'"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSQLAccountStore(d).All(ctx); err == nil {
		t.Fatal("read a created_at that is not a number")
	}

	clk := clock.NewFrozen(seedNow)
	sessions := NewSQLSessionStore(d, clk.Now)
	key := strings.Repeat("ab", 32)
	_ = sessions.Save(ctx, key, Session{CSRFToken: "t"}, time.Hour)
	if _, err := d.Exec(ctx, "UPDATE "+quoted(d, sessionsTable)+" SET data = '{'"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := sessions.Load(ctx, key); found || err != nil {
		t.Fatalf("got %v, %v", found, err)
	}
}

// A flood of guests' sessions costs no sweep of the table on every save:
// one a minute at most, by each store, deleting only the expired rows.
func TestTheSQLSessionStoreSweepsAtMostOnceAMinute(t *testing.T) {
	ctx := context.Background()
	d := onSQLite(t, enums.DialectSQLite)
	clk := clock.NewFrozen(seedNow)
	store := NewSQLSessionStore(d, clk.Now)
	count := func() int64 {
		n, err := d.Int(ctx, "SELECT COUNT(*) FROM "+quoted(d, sessionsTable))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for i := range 20 {
		_ = store.Save(ctx, fmt.Sprintf("%064d", i), Session{}, time.Second)
		clk.Advance(time.Second)
	}
	if store.sweeps != 1 || count() != 20 {
		t.Fatalf("%d sweeps, %d rows", store.sweeps, count())
	}
	clk.Set(seedNow.Add(sweepInterval - time.Second))
	_ = store.Save(ctx, "late", Session{}, time.Hour)
	if store.sweeps != 1 {
		t.Fatalf("%d sweeps before the minute is up", store.sweeps)
	}
	clk.Set(seedNow.Add(sweepInterval))
	_ = store.Save(ctx, "next", Session{}, time.Hour)
	if store.sweeps != 2 || count() != 2 {
		t.Fatalf("%d sweeps, %d rows", store.sweeps, count())
	}
}

// A sweep that fails fails no save (the session is stored), and the
// next save sweeps again; a save that fails sweeps nothing.
func TestASweepThatFailsFailsNoSave(t *testing.T) {
	ctx := context.Background()
	_, file := sqltest.OpenSQLite(t)
	withTables(t, sqltest.Open(t, file), enums.DialectSQLite, enums.DialectSQLite, sqlTestPrefix)
	db, f := sqltest.OpenFaults(t, file)
	d, _ := sqlstore.NewDatabase(db, enums.DialectSQLite, sqlTestPrefix)
	clk := clock.NewFrozen(seedNow)
	store := NewSQLSessionStore(d, clk.Now)

	f.Arm(1)
	err := store.Save(ctx, "a", Session{CSRFToken: "a"}, time.Hour)
	f.Disarm()
	if !errors.Is(err, sqltest.ErrFault) || store.sweeps != 0 {
		t.Fatalf("got %v, %d sweeps", err, store.sweeps)
	}

	f.Arm(2) // the upsert works, the sweep fails
	err = store.Save(ctx, "b", Session{CSRFToken: "b"}, time.Hour)
	f.Disarm()
	if err != nil || store.sweeps != 1 || store.sweepErrors != 1 {
		t.Fatalf("got %v, %d sweeps, %d failed", err, store.sweeps, store.sweepErrors)
	}
	if s, found, err := store.Load(ctx, "b"); err != nil || !found || s.CSRFToken != "b" {
		t.Fatalf("got %+v, %v, %v", s, found, err)
	}
	if err := store.Save(ctx, "c", Session{}, time.Hour); err != nil || store.sweeps != 2 || store.sweepErrors != 1 {
		t.Fatalf("got %v, %d sweeps, %d failed", err, store.sweeps, store.sweepErrors)
	}
	if err := store.Save(ctx, "d", Session{}, time.Hour); err != nil || store.sweeps != 2 {
		t.Fatalf("got %v, %d sweeps", err, store.sweeps)
	}
}

// Every error of the driver comes back from every method.
func TestTheSQLStoresReturnEveryDriverError(t *testing.T) {
	for _, dialect := range []enums.Dialect{enums.DialectSQLite, enums.DialectPostgreSQL} {
		t.Run(string(dialect), func(t *testing.T) {
			_, file := sqltest.OpenSQLite(t)
			seed := withTables(t, sqltest.Open(t, file), enums.DialectSQLite, dialect, sqlTestPrefix)
			ctx := context.Background()
			if _, err := NewSQLAccountStore(seed).Insert(ctx, Account{Username: "ada", TwoFactor: TwoFactor{RecoveryCodes: []string{"a"}}}); err != nil {
				t.Fatal(err)
			}
			db, f := sqltest.OpenFaults(t, file)
			d, _ := sqlstore.NewDatabase(db, dialect, sqlTestPrefix)
			accounts := NewSQLAccountStore(d)
			clk := clock.NewFrozen(seedNow)
			n, step := 0, int64(0)
			// A store that swept already: a save is one statement.
			swept := NewSQLSessionStore(d, clk.Now)
			if err := swept.Save(ctx, "k", Session{}, time.Hour); err != nil {
				t.Fatal(err)
			}
			for name, op := range map[string]func(ctx context.Context) error{
				"insert": func(ctx context.Context) error {
					n++
					_, err := accounts.Insert(ctx, Account{Username: fmt.Sprintf("user%d", n)})
					return err
				},
				"insert a name taken": func(ctx context.Context) error {
					_, err := accounts.Insert(ctx, Account{Username: "ada"})
					if errors.Is(err, ErrUsernameTaken) {
						return nil
					}
					return err
				},
				"find": func(ctx context.Context) error {
					_, _, err := accounts.Find(ctx, 1)
					return err
				},
				"all": func(ctx context.Context) error {
					_, err := accounts.All(ctx)
					return err
				},
				"password": func(ctx context.Context) error { return accounts.SetPassword(ctx, 1, "h", seedNow) },
				"no account": func(ctx context.Context) error {
					return ignore(accounts.SetPassword(ctx, 99, "h", seedNow), ErrNoAccount)
				},
				"two-factor": func(ctx context.Context) error {
					return accounts.SetTwoFactor(ctx, 1, TwoFactor{RecoveryCodes: []string{"a"}}, seedNow)
				},
				"login":       func(ctx context.Context) error { return accounts.RecordLogin(ctx, 1, seedNow, "192.0.2.1") },
				"step":        func(ctx context.Context) error { step++; _, err := accounts.UseTOTPStep(ctx, 1, step); return err },
				"a step used": func(ctx context.Context) error { _, err := accounts.UseTOTPStep(ctx, 1, 0); return err },
				"codes": func(ctx context.Context) error {
					_, err := accounts.SwapRecoveryCodes(ctx, 1, []string{"a"}, []string{"a"})
					return err
				},
				"codes swapped": func(ctx context.Context) error { return swapBack(ctx, accounts) },
				"session save": func(ctx context.Context) error {
					return swept.Save(ctx, "k", Session{UserID: 1}, time.Hour)
				},
				"insert in a transaction": func(ctx context.Context) error {
					tx, err := db.BeginTx(ctx, nil)
					if err != nil {
						return err
					}
					n++
					if _, err := NewSQLAccountStore(d.WithTx(tx)).Insert(ctx, Account{Username: fmt.Sprintf("tx%d", n)}); err != nil {
						_ = tx.Rollback()
						return err
					}
					return tx.Commit()
				},
				"session load": func(ctx context.Context) error {
					_, _, err := NewSQLSessionStore(d, clk.Now).Load(ctx, "k")
					return err
				},
				"session delete": func(ctx context.Context) error { return NewSQLSessionStore(d, clk.Now).Delete(ctx, "k") },
				"policy":         func(ctx context.Context) error { _, err := NewSQLTwoFactorPolicy(d).Roles(ctx); return err },
				"policy set": func(ctx context.Context) error {
					return NewSQLTwoFactorPolicy(d).SetRoles(ctx, []enums.Role{enums.RoleAdmin}, seedNow)
				},
			} {
				sqltest.Sweep(t, f, name, op)
			}
		})
	}
}

func ignore(err, expected error) error {
	if errors.Is(err, expected) {
		return nil
	}
	return err
}

// swapBack swaps account 1's codes to b and back to a, as far as it gets.
func swapBack(ctx context.Context, accounts *SQLAccountStore) error {
	if _, err := accounts.SwapRecoveryCodes(ctx, 1, []string{"a"}, []string{"b"}); err != nil {
		return err
	}
	_, err := accounts.SwapRecoveryCodes(ctx, 1, []string{"b"}, []string{"a"})
	return err
}

// MySQL's statements, which SQLite cannot run: its quoting and upsert,
// and an update that changes no row of an account there is (MySQL
// counts the rows changed, not the rows found).
func TestTheSQLStoresOnMySQL(t *testing.T) {
	ctx := context.Background()
	s := &sqltest.Scripted{Answer: func(query string, _ []driver.NamedValue) (*sqltest.Result, error) {
		if strings.HasPrefix(query, "SELECT COUNT(*)") {
			return sqltest.One(int64(1)), nil
		}
		return &sqltest.Result{}, nil
	}}
	d, err := sqlstore.NewDatabase(sqltest.OpenScripted(t, s), enums.DialectMySQL, "x_")
	if err != nil {
		t.Fatal(err)
	}
	if err := NewSQLAccountStore(d).RecordLogin(ctx, 1, seedNow, ""); err != nil {
		t.Fatalf("an update that changes nothing: %v", err)
	}
	if used, err := NewSQLAccountStore(d).UseTOTPStep(ctx, 1, 5); used || err != nil {
		t.Fatalf("a step used: %v, %v", used, err)
	}
	if err := NewSQLSessionStore(d, func() time.Time { return seedNow }).Save(ctx, "k", Session{}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := NewSQLTwoFactorPolicy(d).SetRoles(ctx, nil, seedNow); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"UPDATE `x_panel_users` SET last_login_at = ?, last_login_ip = ? WHERE id = ?",
		"SELECT COUNT(*) FROM `x_panel_users` WHERE id = ?",
		"UPDATE `x_panel_users` SET two_factor_last_step = ? WHERE id = ? AND (two_factor_last_step IS NULL OR two_factor_last_step < ?)",
		"SELECT COUNT(*) FROM `x_panel_users` WHERE id = ?",
		"INSERT INTO `x_panel_sessions` (id, account_id, data, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE " +
			"account_id = VALUES(account_id), data = VALUES(data), last_seen_at = VALUES(last_seen_at), expires_at = VALUES(expires_at)",
		"DELETE FROM `x_panel_sessions` WHERE expires_at <= ?",
		"INSERT INTO `x_panel_files` (name, type, content, updated_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE " +
			"type = VALUES(type), content = VALUES(content), updated_at = VALUES(updated_at)",
	}
	if got := s.Statements(); !slices.Equal(got, want) {
		t.Errorf("statements = %q", got)
	}
}
