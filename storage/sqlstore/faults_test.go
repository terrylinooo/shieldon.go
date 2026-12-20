package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// faulty returns a Database of dialect whose driver calls fail on demand,
// over a seeded SQLite file: a rule, a log entry, a setting and a
// provider holding two entries.
func faulty(t *testing.T, dialect enums.Dialect) (*sqlstore.Database, *faults) {
	t.Helper()
	db, file := openSQLite(t)
	seed := onDB(t, db, dialect)
	ctx := t.Context()
	c := clock.NewFrozenAt(1_700_000_000)
	rule, _ := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, c.Now(), c.Now().Add(time.Hour))
	entry, _ := logs.NewEntry("192.0.2.1", enums.ActionDeny, enums.ReasonIPDenied, c.Now())
	steps := []error{
		sqlstore.NewRuleRepository(seed, c).Save(ctx, rule),
		sqlstore.NewLogRepository(seed).Append(ctx, entry),
		sqlstore.NewSettingsRepository(seed).Put(ctx, map[string]any{"a": 1}),
		sqlstore.NewEdgeStateRepository(seed).Record(ctx, edge.SyncResult{Name: "cf", Held: []string{"192.0.2.1/32", "192.0.2.2/32"}}, c.Now()),
	}
	for _, err := range steps {
		if err != nil {
			t.Fatal(err)
		}
	}
	f := &faults{inner: cliConnector{binary: mustLookPath(t), file: file}}
	fdb := sql.OpenDB(f)
	fdb.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = fdb.Close() })
	d, err := sqlstore.NewDatabase(fdb, dialect, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	return d, f
}

// sweep runs op failing its first driver call, then its second, and so on
// until a run makes fewer calls than the one that fails: every injected
// fault must come back as op's error, and the clean run must succeed.
func sweep(t *testing.T, f *faults, name string, op func(ctx context.Context) error) {
	t.Helper()
	for n := 1; n < 1000; n++ {
		f.arm(n)
		err := op(t.Context())
		if calls := f.disarm(); calls < n {
			if err != nil {
				t.Errorf("%s: clean run failed: %v", name, err)
			}
			return
		}
		if !errors.Is(err, errFault) {
			t.Errorf("%s: fault at call %d: err = %v", name, n, err)
		}
	}
	t.Errorf("%s: never ran clean", name)
}

func TestReturnsEveryDriverError(t *testing.T) {
	for _, dialect := range dialects {
		t.Run(string(dialect), func(t *testing.T) {
			d, f := faulty(t, dialect)
			c := clock.NewFrozenAt(1_700_000_000)
			counters := sqlstore.NewCounterStore(d, c)
			repo := sqlstore.NewRuleRepository(d, c)
			logRepo := sqlstore.NewLogRepository(d)
			settings := sqlstore.NewSettingsRepository(d)
			edges := sqlstore.NewEdgeStateRepository(d)
			after, _ := rules.Deny("192.0.2.9", enums.ReasonManualBan, c.Now().Add(time.Hour), time.Time{})
			allow, _ := rules.Allow("192.0.2.5", c.Now(), time.Time{})
			query, _ := logs.NewQuery(logs.ForIP("192.0.2.1"), logs.ForAction(enums.ActionDeny))
			entry, _ := logs.NewEntry("192.0.2.3", enums.ActionAllow, "", c.Now())
			held := []string{"192.0.2.2/32", "192.0.2.3/32"}
			ops := map[string]func(ctx context.Context) error{
				"increment":    func(ctx context.Context) error { _, err := counters.Increment(ctx, "k", 60); return err },
				"get":          func(ctx context.Context) error { _, err := counters.Get(ctx, "k"); return err },
				"forget":       func(ctx context.Context) error { return counters.Forget(ctx, "k") },
				"touch":        func(ctx context.Context) error { _, err := counters.Touch(ctx, "p", "m", 60); return err },
				"forget pool":  func(ctx context.Context) error { return counters.ForgetPool(ctx, "p") },
				"prune counts": func(ctx context.Context) error { _, err := counters.Prune(ctx); return err },
				"find":         func(ctx context.Context) error { _, err := repo.Find(ctx, "192.0.2.1"); return err },
				"save":         func(ctx context.Context) error { return repo.Save(ctx, allow) },
				"delete": func(ctx context.Context) error {
					_, err := repo.Delete(ctx, "192.0.2.8", enums.RuleTypeAllow)
					return err
				},
				"record attempt": func(ctx context.Context) error {
					_, err := repo.RecordAttempt(ctx, "192.0.2.1", 5, 1800)
					return err
				},
				"escalate": func(ctx context.Context) error { _, err := repo.Escalate(ctx, "192.0.2.8"); return err },
				"lift":     func(ctx context.Context) error { _, err := repo.Lift(ctx, "192.0.2.8"); return err },
				"list": func(ctx context.Context) error {
					_, err := repo.List(ctx, enums.RuleTypeTemporaryDeny, 10, 0)
					return err
				},
				"count":       func(ctx context.Context) error { _, err := repo.Count(ctx, ""); return err },
				"edge bans":   func(ctx context.Context) error { _, err := repo.EdgeBans(ctx, false, 10, &after); return err },
				"count edge":  func(ctx context.Context) error { _, err := repo.CountEdgeBans(ctx); return err },
				"prune rules": func(ctx context.Context) error { _, err := repo.Prune(ctx, c.Now()); return err },
				"append":      func(ctx context.Context) error { return logRepo.Append(ctx, entry) },
				"query":       func(ctx context.Context) error { _, err := logRepo.Query(ctx, query); return err },
				"count logs":  func(ctx context.Context) error { _, err := logRepo.Count(ctx, query); return err },
				"prune logs":  func(ctx context.Context) error { _, err := logRepo.Prune(ctx, c.Now().Add(-time.Hour)); return err },
				"all":         func(ctx context.Context) error { _, err := settings.All(ctx); return err },
				"get setting": func(ctx context.Context) error { _, _, err := settings.Get(ctx, "a"); return err },
				"put":         func(ctx context.Context) error { return settings.Put(ctx, map[string]any{"a": 1, "b": 2}) },
				"forget keys": func(ctx context.Context) error { return settings.Forget(ctx, "zz") },
				"record": func(ctx context.Context) error {
					return edges.Record(ctx, edge.SyncResult{Name: "cf", Held: held}, c.Now())
				},
				"syncs":   func(ctx context.Context) error { _, err := edges.Syncs(ctx); return err },
				"holders": func(ctx context.Context) error { _, err := edges.Holders(ctx, held); return err },
				"entries": func(ctx context.Context) error {
					_, err := edges.Entries(ctx, "cf", "192", 10, 0)
					return err
				},
				"count entries": func(ctx context.Context) error { _, err := edges.CountEntries(ctx, "cf", ""); return err },
				"keep only":     func(ctx context.Context) error { return edges.KeepOnly(ctx, []string{"cf"}) },
				"create":        func(ctx context.Context) error { return sqlstore.NewSchema(sqliteOn(t, d)).Create(ctx) },
			}
			for name, op := range ops {
				sweep(t, f, name, op)
			}
			// Last, as it empties the database.
			sweep(t, f, "drop", func(ctx context.Context) error { return sqlstore.NewSchema(d).Drop(ctx) })
		})
	}
}

// sqliteOn is d with the SQLite dialect, to run the SQLite schema.
func sqliteOn(t *testing.T, d *sqlstore.Database) *sqlstore.Database {
	t.Helper()
	s, err := sqlstore.NewDatabase(d.DB(), enums.DialectSQLite, d.Prefix())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRefusesRowsNoStoreWrites(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	ctx := t.Context()
	c := clock.NewFrozenAt(1_700_000_000)
	repo := sqlstore.NewRuleRepository(d, c)
	logRepo := sqlstore.NewLogRepository(d)
	edges := sqlstore.NewEdgeStateRepository(d)
	rulesTable, logsTable, syncsTable := table(t, d, "rules"), table(t, d, "logs"), table(t, d, "edge_syncs")
	query, _ := logs.NewQuery()

	cases := []struct {
		insert  string
		args    []any
		read    func() error
		corrupt bool
	}{
		{"INSERT INTO " + rulesTable + " VALUES (?, ?, ?, ?, NULL, 0, NULL)", []any{"192.0.2.1", "bogus", "manual_ban", int64(1)},
			func() error { _, err := repo.Find(ctx, "192.0.2.1"); return err }, true},
		{"INSERT INTO " + rulesTable + " VALUES (?, ?, ?, ?, NULL, 0, NULL)", []any{"192.0.2.1", "deny", "bogus", int64(1)},
			func() error { _, err := repo.Find(ctx, "192.0.2.1"); return err }, true},
		{"INSERT INTO " + rulesTable + " VALUES (?, ?, ?, ?, ?, 0, NULL)", []any{"192.0.2.1", "deny", "manual_ban", int64(1_700_000_200), int64(1_700_000_100)},
			func() error { _, err := repo.List(ctx, "", 10, 0); return err }, true},
		{"INSERT INTO " + rulesTable + " VALUES (?, ?, ?, ?, NULL, 0, NULL)", []any{"192.0.2.1", "deny", "manual_ban", "soon"},
			func() error { _, err := repo.Find(ctx, "192.0.2.1"); return err }, false},
		{"INSERT INTO " + logsTable + " (ip, action, reason, method, path, user_agent, occurred_at) VALUES (?, ?, ?, 'GET', '/', '', 1)", []any{"192.0.2.1", "bogus", nil},
			func() error { _, err := logRepo.Query(ctx, query); return err }, true},
		{"INSERT INTO " + logsTable + " (ip, action, reason, method, path, user_agent, occurred_at) VALUES (?, ?, ?, 'GET', '/', '', 1)", []any{"192.0.2.1", "deny", "bogus"},
			func() error { _, err := logRepo.Query(ctx, query); return err }, true},
		{"INSERT INTO " + logsTable + " (ip, action, reason, method, path, user_agent, occurred_at) VALUES (?, ?, ?, 'GET', '/', '', 1)", []any{"nope", "deny", nil},
			func() error { _, err := logRepo.Query(ctx, query); return err }, true},
		{"INSERT INTO " + logsTable + " (ip, action, reason, method, path, user_agent, occurred_at) VALUES (?, ?, ?, 'GET', '/', '', 'soon')", []any{"192.0.2.1", "deny", nil},
			func() error { _, err := logRepo.Query(ctx, query); return err }, false},
		{"INSERT INTO " + syncsTable + " (name, provider, synced_at, excluded) VALUES (?, ?, ?, '{}')", []any{"cf", "Cloudflare", "soon"},
			func() error { _, err := edges.Syncs(ctx); return err }, false},
	}
	for i, c := range cases {
		mustExec(t, d, "DELETE FROM "+rulesTable)
		mustExec(t, d, "DELETE FROM "+logsTable)
		mustExec(t, d, "DELETE FROM "+syncsTable)
		mustExec(t, d, c.insert, c.args...)
		err := c.read()
		if err == nil || errors.Is(err, sqlstore.ErrCorruptRow) != c.corrupt {
			t.Errorf("case %d: err = %v", i, err)
		}
		if c.corrupt && !strings.HasPrefix(err.Error(), "sqlstore: corrupt row: ") {
			t.Errorf("case %d: message %q", i, err)
		}
	}
	if _, err := d.Int(ctx, "SELECT 'x'"); err == nil {
		t.Error("an integer read from text")
	}
}

func TestReadsTheSystemClockByDefault(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	if n, err := sqlstore.NewRuleRepository(d, nil).Count(t.Context(), ""); n != 0 || err != nil {
		t.Errorf("count = %d %v", n, err)
	}
	if n, err := sqlstore.NewCounterStore(d, nil).Increment(t.Context(), "k", 1); n != 1 || err != nil {
		t.Errorf("increment = %d %v", n, err)
	}
}
