package sqlstore_test

// tests/Core/Storage/DatabaseTest.php. "quotes identifiers per dialect" and
// "builds an upsert per dialect" are in enums/enums_test.go, with
// enums.Dialect. "requires a connection that throws on errors" has no Go
// counterpart: database/sql always returns errors.

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func TestAcceptsAnEmptyOrIdentifierPrefix(t *testing.T) {
	db, _ := sqltest.OpenSQLite(t)
	for _, prefix := range []string{"", "shieldon_", "App_2", "_x"} {
		d, err := sqlstore.NewDatabase(db, enums.DialectSQLite, prefix)
		if err != nil {
			t.Fatal(err)
		}
		if got := table(t, d, "rules"); got != `"`+prefix+`rules"` {
			t.Errorf("table = %s", got)
		}
		if d.Prefix() != prefix || d.DB() != db || d.Dialect() != enums.DialectSQLite || d.InTransaction() {
			t.Error("accessors are wrong")
		}
	}
}

func TestRejectsAPrefixThatIsNotAnIdentifier(t *testing.T) {
	db, _ := sqltest.OpenSQLite(t)
	for _, prefix := range []string{"1x", "shieldon_\n", "a-b", "a b", `x"; DROP TABLE users; --`, strings.Repeat("p", 33)} {
		_, err := sqlstore.NewDatabase(db, enums.DialectSQLite, prefix)
		if !errors.Is(err, storage.ErrInvalidArgument) || !strings.HasPrefix(err.Error(), "The table prefix must be empty or up to 32 letters") {
			t.Errorf("%q: %v", prefix, err)
		}
	}
}

func TestRejectsAnUnsupportedDriver(t *testing.T) {
	db, _ := sqltest.OpenSQLite(t)
	_, err := sqlstore.NewDatabase(db, enums.Dialect("sqlsrv"), "")
	if !errors.Is(err, storage.ErrInvalidArgument) || err.Error() != `The "sqlsrv" SQL dialect is not supported; use mysql, pgsql or sqlite.` {
		t.Errorf("err = %v", err)
	}
}

func TestRejectsATableThatIsNotOneOfItsOwn(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	if _, err := d.Table("users"); !errors.Is(err, storage.ErrInvalidArgument) || err.Error() != `"users" is not a Shieldon table.` {
		t.Errorf("err = %v", err)
	}
	if name, err := d.Name("rules", "_x"); name != testPrefix+"rules_x" || err != nil {
		t.Errorf("name = %s %v", name, err)
	}
}

var errBoom = errors.New("boom")

func TestRunsACallbackInATransactionAndRollsItBackOnFailure(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	ctx := t.Context()
	settings := table(t, d, "settings")
	err := d.Atomically(ctx, func(tx *sqlstore.Database) error {
		if !tx.InTransaction() {
			t.Error("not in a transaction")
		}
		mustExec(t, tx, "INSERT INTO "+settings+" (name, value) VALUES ('a', '1')")
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Errorf("err = %v", err)
	}
	if n := mustInt(t, d, "SELECT COUNT(*) FROM "+settings); n != 0 {
		t.Errorf("count = %d", n)
	}
	done := ""
	if err := d.Atomically(ctx, func(*sqlstore.Database) error { done = "done"; return nil }); err != nil || done != "done" {
		t.Errorf("%q %v", done, err)
	}
	if d.InTransaction() {
		t.Error("still in a transaction")
	}
}

func TestRollsBackWhenTheCallbackPanics(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	settings := table(t, d, "settings")
	func() {
		defer func() { _ = recover() }()
		_ = d.Atomically(t.Context(), func(tx *sqlstore.Database) error {
			mustExec(t, tx, "INSERT INTO "+settings+" (name, value) VALUES ('a', '1')")
			panic("callback failed")
		})
	}()
	if n := mustInt(t, d, "SELECT COUNT(*) FROM "+settings); n != 0 {
		t.Errorf("count = %d", n)
	}
}

func TestJoinsATransactionTheCallerAlreadyOpened(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	ctx := t.Context()
	settings := table(t, d, "settings")
	tx, err := d.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	joined := d.WithTx(tx)
	if err := joined.Atomically(ctx, func(on *sqlstore.Database) error {
		_, err := on.Exec(ctx, "INSERT INTO "+settings+" (name, value) VALUES ('a', '1')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !joined.InTransaction() {
		t.Error("not in a transaction")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("the transaction was not left open: %v", err)
	}
	if n := mustInt(t, d, "SELECT COUNT(*) FROM "+settings); n != 0 {
		t.Errorf("count = %d", n)
	}
}

func TestCreatesPrefixedTablesAndIndexesForEveryDialect(t *testing.T) {
	db, _ := sqltest.OpenSQLite(t)
	for _, dialect := range enums.Dialects() {
		d, _ := sqlstore.NewDatabase(db, dialect, "app_")
		sql := strings.Join(sqlstore.NewSchema(d).Statements(), "\n")
		for _, want := range []string{"app_rules", "app_logs", "app_settings", "app_counters", "app_pool_members", "app_pool_members_pool_member_unique", "app_edge_syncs", "app_edge_entries"} {
			if !strings.Contains(sql, want) {
				t.Errorf("%s: no %s", dialect, want)
			}
		}
		if strings.Contains(sql, "shieldon_") {
			t.Errorf("%s: default prefix used", dialect)
		}
		// Hex hashes need one byte per character, not the four utf8mb4 reserves.
		if dialect == enums.DialectMySQL {
			if !strings.Contains(sql, "member CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL") {
				t.Errorf("%s: member column", dialect)
			}
		} else if !strings.Contains(sql, "member CHAR(64) NOT NULL") || strings.Contains(sql, "ascii") {
			t.Errorf("%s: member column", dialect)
		}
	}
}

// The statements match PHP's PdoSchema::statements() for each dialect.
func TestWritesTheSchemaOfEachDialectAsPHPDoes(t *testing.T) {
	db, _ := sqltest.OpenSQLite(t)
	want := map[enums.Dialect][]string{
		enums.DialectMySQL: {
			"CREATE TABLE IF NOT EXISTS `x_rules` (\n    ip VARCHAR(45) NOT NULL PRIMARY KEY,\n    type VARCHAR(16) NOT NULL,\n    reason VARCHAR(32) NOT NULL,\n    created_at BIGINT NOT NULL,\n    expires_at BIGINT NULL,\n    attempts INTEGER NOT NULL DEFAULT 0,\n    last_attempt_at BIGINT NULL,\n    KEY `x_rules_type_created_at_index` (type, created_at),\n    KEY `x_rules_type_reason_created_at_index` (type, reason, created_at),\n    KEY `x_rules_type_expires_at_created_at_index` (type, expires_at, created_at),\n    KEY `x_rules_created_at_index` (created_at),\n    KEY `x_rules_expires_at_index` (expires_at)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
			"CREATE TABLE IF NOT EXISTS `x_logs` (\n    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,\n    ip VARCHAR(45) NOT NULL,\n    action VARCHAR(16) NOT NULL,\n    reason VARCHAR(32) NULL,\n    detail VARCHAR(255) NULL,\n    method VARCHAR(16) NOT NULL,\n    path VARCHAR(2048) NOT NULL,\n    user_agent VARCHAR(512) NOT NULL,\n    occurred_at BIGINT NOT NULL,\n    KEY `x_logs_occurred_at_index` (occurred_at),\n    KEY `x_logs_ip_occurred_at_index` (ip, occurred_at)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		},
		enums.DialectPostgreSQL: {
			"CREATE TABLE IF NOT EXISTS \"x_rules\" (\n    ip VARCHAR(45) COLLATE \"C\" NOT NULL PRIMARY KEY,\n    type VARCHAR(16) NOT NULL,\n    reason VARCHAR(32) NOT NULL,\n    created_at BIGINT NOT NULL,\n    expires_at BIGINT NULL,\n    attempts INTEGER NOT NULL DEFAULT 0,\n    last_attempt_at BIGINT NULL\n)",
			"CREATE INDEX IF NOT EXISTS \"x_rules_type_created_at_index\" ON \"x_rules\" (type, created_at)",
		},
		enums.DialectSQLite: {
			"CREATE TABLE IF NOT EXISTS \"x_rules\" (\n    ip VARCHAR(45) NOT NULL PRIMARY KEY,\n    type VARCHAR(16) NOT NULL,\n    reason VARCHAR(32) NOT NULL,\n    created_at INTEGER NOT NULL,\n    expires_at INTEGER NULL,\n    attempts INTEGER NOT NULL DEFAULT 0,\n    last_attempt_at INTEGER NULL\n)",
			"CREATE INDEX IF NOT EXISTS \"x_rules_type_created_at_index\" ON \"x_rules\" (type, created_at)",
		},
	}
	for dialect, first := range want {
		d, _ := sqlstore.NewDatabase(db, dialect, "x_")
		statements := sqlstore.NewSchema(d).Statements()
		for i, w := range first {
			if statements[i] != w {
				t.Errorf("%s statement %d:\n%s\nwant\n%s", dialect, i, statements[i], w)
			}
		}
	}
	d, _ := sqlstore.NewDatabase(db, enums.DialectPostgreSQL, "x_")
	all := strings.Join(sqlstore.NewSchema(d).Statements(), "\n")
	for _, w := range []string{"id BIGSERIAL PRIMARY KEY", `CREATE UNIQUE INDEX IF NOT EXISTS "x_pool_members_pool_member_unique" ON "x_pool_members" (pool, member)`} {
		if !strings.Contains(all, w) {
			t.Errorf("no %s", w)
		}
	}
}

func TestDropsItsTables(t *testing.T) {
	d := newDatabase(t, enums.DialectSQLite)
	if err := sqlstore.NewSchema(d).Drop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := mustInt(t, d, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name LIKE ?", testPrefix+"%"); n != 0 {
		t.Errorf("%d tables left", n)
	}
	if got := sqlstore.Tables(); len(got) != 7 || got[0] != "rules" || got[6] != "edge_entries" {
		t.Errorf("tables = %v", got)
	}
}

func TestSendsPostgreSQLPlaceholdersOutsideQuotedText(t *testing.T) {
	d := newDatabase(t, enums.DialectPostgreSQL)
	n := mustInt(t, d, `SELECT COUNT(*) FROM `+table(t, d, "settings")+` WHERE name = ? OR name = '?' OR name = "?" OR value = ?`, "a", "b")
	if n != 0 {
		t.Errorf("count = %d", n)
	}
	if n := mustInt(t, d, "SELECT 7"); n != 7 {
		t.Errorf("value = %d", n)
	}
	if n := mustInt(t, d, "SELECT NULL"); n != 0 {
		t.Errorf("null = %d", n)
	}
}

// A package's own tables, beside the stores': created, listed and dropped
// as the stores' are, under names it cannot take from them.
func TestASchemaOfOwnTables(t *testing.T) {
	db, _ := sqltest.OpenSQLite(t)
	d, _ := sqlstore.NewDatabase(db, enums.DialectSQLite, "p_")
	types := sqlstore.NewSchema(d).Types()
	own := []sqlstore.TableDef{{Name: "things", Columns: []string{types.ID, "at " + types.BigInt + " NOT NULL"},
		Indexes: []sqlstore.IndexDef{{Suffix: "_at_index", Columns: []string{"at"}}}}}
	schema, err := sqlstore.NewSchemaOf(d, own)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"CREATE TABLE IF NOT EXISTS \"p_things\" (\n    id INTEGER PRIMARY KEY AUTOINCREMENT,\n    at INTEGER NOT NULL\n)",
		`CREATE INDEX IF NOT EXISTS "p_things_at_index" ON "p_things" (at)`,
	}
	if got := schema.Statements(); !slices.Equal(got, want) {
		t.Errorf("statements = %q", got)
	}
	if err := schema.Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	mustExec(t, d, `INSERT INTO "p_things" (at) VALUES (?)`, int64(1))
	if err := schema.Drop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(t.Context(), `SELECT * FROM "p_things"`); err == nil {
		t.Error("the table is still there")
	}
	if none, err := sqlstore.NewSchemaOf(d, nil); err != nil || len(none.Statements()) != 0 {
		t.Errorf("no tables: %q, %v", none.Statements(), err)
	}
	for _, bad := range []sqlstore.TableDef{
		{Name: "rules"}, {Name: ""}, {Name: "Things"}, {Name: "1things"}, {Name: `x"; DROP TABLE y; --`},
		{Name: "things", Indexes: []sqlstore.IndexDef{{Suffix: "at"}}},
		{Name: "things", Indexes: []sqlstore.IndexDef{{Suffix: "_At"}}},
	} {
		if _, err := sqlstore.NewSchemaOf(d, []sqlstore.TableDef{bad}); !errors.Is(err, storage.ErrInvalidArgument) {
			t.Errorf("%+v: err = %v", bad, err)
		}
	}
	for dialect, want := range map[enums.Dialect]sqlstore.ColumnTypes{
		enums.DialectMySQL:      {BigInt: "BIGINT", ID: "id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY", ASCII: " CHARACTER SET ascii COLLATE ascii_bin"},
		enums.DialectPostgreSQL: {BigInt: "BIGINT", ID: "id BIGSERIAL PRIMARY KEY", Binary: ` COLLATE "C"`},
		enums.DialectSQLite:     {BigInt: "INTEGER", ID: "id INTEGER PRIMARY KEY AUTOINCREMENT"},
	} {
		d, _ := sqlstore.NewDatabase(nil, dialect, "")
		if got := sqlstore.NewSchema(d).Types(); got != want {
			t.Errorf("%s: %+v", dialect, got)
		}
	}
}
