package sqlstore_test

import (
	"database/sql"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// dialects are the dialects the stores run on in the tests. PostgreSQL's
// statements run on SQLite too: its upserts, RETURNING and $n placeholders
// are SQLite's, over tables the SQLite schema created (the PostgreSQL
// schema itself is checked as text).
var dialects = []enums.Dialect{enums.DialectSQLite, enums.DialectPostgreSQL}

const testPrefix = "t1234abcd_"

// newDatabase returns a Database of dialect over a fresh SQLite file with
// the tables created.
func newDatabase(t *testing.T, dialect enums.Dialect) *sqlstore.Database {
	t.Helper()
	db, _ := sqltest.OpenSQLite(t)
	return onDB(t, db, dialect)
}

// onDB returns a Database of dialect over db, creating the tables.
func onDB(t *testing.T, db *sql.DB, dialect enums.Dialect) *sqlstore.Database {
	t.Helper()
	schemaDB, err := sqlstore.NewDatabase(db, enums.DialectSQLite, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlstore.NewSchema(schemaDB).Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	d, err := sqlstore.NewDatabase(db, dialect, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mustExec(t *testing.T, d *sqlstore.Database, query string, args ...any) {
	t.Helper()
	if _, err := d.Exec(t.Context(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func mustInt(t *testing.T, d *sqlstore.Database, query string, args ...any) int64 {
	t.Helper()
	n, err := d.Int(t.Context(), query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func table(t *testing.T, d *sqlstore.Database, name string) string {
	t.Helper()
	quoted, err := d.Table(name)
	if err != nil {
		t.Fatal(err)
	}
	return quoted
}
