package sqlstore_test

import (
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func mysqlDatabase(t *testing.T, s *sqltest.Scripted) *sqlstore.Database {
	t.Helper()
	d, err := sqlstore.NewDatabase(sqltest.OpenScripted(t, s), enums.DialectMySQL, "x_")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestIncrementsOnMySQLThroughLastInsertIDOnOneConnection(t *testing.T) {
	s := &sqltest.Scripted{Answer: func(query string, _ []driver.NamedValue) (*sqltest.Result, error) {
		if query == "SELECT LAST_INSERT_ID()" {
			return sqltest.One(int64(3)), nil
		}
		return &sqltest.Result{Affected: 1}, nil
	}}
	store := sqlstore.NewCounterStore(mysqlDatabase(t, s), clock.NewFrozenAt(100))
	if got, err := store.Increment(t.Context(), "k", 60); got != 3 || err != nil {
		t.Fatalf("increment = %d %v", got, err)
	}
	log := s.Statements()
	want := "INSERT INTO `x_counters` (name, value, expires_at) VALUES (?, LAST_INSERT_ID(1), ?)\n                ON DUPLICATE KEY UPDATE\n                    value = LAST_INSERT_ID(IF(expires_at <= ?, 1, value + 1)),\n                    expires_at = IF(expires_at <= ?, VALUES(expires_at), expires_at)"
	if len(log) != 2 || log[0] != want || log[1] != "SELECT LAST_INSERT_ID()" {
		t.Errorf("statements = %q", log)
	}

	// In a transaction the caller opened, both run there.
	d := mysqlDatabase(t, s)
	tx, err := d.DB().BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sqlstore.NewCounterStore(d.WithTx(tx), clock.NewFrozenAt(100)).Increment(t.Context(), "k", 60); got != 3 || err != nil {
		t.Errorf("increment in a transaction = %d %v", got, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if log := s.Statements()[2:]; len(log) != 4 || log[0] != "BEGIN" || log[3] != "COMMIT" {
		t.Errorf("statements = %q", log)
	}
}

func TestReturnsTheErrorsOfAMySQLIncrement(t *testing.T) {
	errDown := errors.New("down")
	for _, failing := range []string{"connect", "INSERT", "SELECT"} {
		s := &sqltest.Scripted{Answer: func(query string, _ []driver.NamedValue) (*sqltest.Result, error) {
			if strings.HasPrefix(query, failing) {
				return nil, errDown
			}
			return sqltest.One(int64(1)), nil
		}}
		if failing == "connect" {
			s.ConnectErr = errDown
		}
		store := sqlstore.NewCounterStore(mysqlDatabase(t, s), nil)
		if _, err := store.Increment(t.Context(), "k", 60); !errors.Is(err, errDown) {
			t.Errorf("%s: err = %v", failing, err)
		}
	}
}

func TestAddsTheIndexesAMySQLTableLacks(t *testing.T) {
	missing := []string{"x_rules_type_reason_created_at_index", "x_pool_members_pool_member_unique"}
	s := &sqltest.Scripted{Answer: func(query string, args []driver.NamedValue) (*sqltest.Result, error) {
		if strings.Contains(query, "information_schema") {
			if slices.Contains(missing, args[1].Value.(string)) {
				return sqltest.One(int64(0)), nil
			}
			return sqltest.One(int64(1)), nil
		}
		return &sqltest.Result{}, nil
	}}
	if err := sqlstore.NewSchema(mysqlDatabase(t, s)).Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	var created []string
	for _, q := range s.Statements() {
		if strings.HasPrefix(q, "CREATE") && !strings.HasPrefix(q, "CREATE TABLE") {
			created = append(created, q)
		}
	}
	want := []string{
		"CREATE INDEX `x_rules_type_reason_created_at_index` ON `x_rules` (type, reason, created_at)",
		"CREATE UNIQUE INDEX `x_pool_members_pool_member_unique` ON `x_pool_members` (pool, member)",
	}
	if !slices.Equal(created, want) {
		t.Errorf("created = %q", created)
	}
	if got := s.Statements()[7]; got != "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?" {
		t.Errorf("lookup = %q", got)
	}
}

func TestReturnsTheErrorsOfASchemaChange(t *testing.T) {
	errDown := errors.New("down")
	for _, failing := range []string{"CREATE TABLE", "SELECT COUNT(*) FROM information_schema", "CREATE INDEX", "DROP TABLE"} {
		s := &sqltest.Scripted{Answer: func(query string, _ []driver.NamedValue) (*sqltest.Result, error) {
			if strings.HasPrefix(query, failing) {
				return nil, errDown
			}
			return sqltest.One(int64(0)), nil
		}}
		schema := sqlstore.NewSchema(mysqlDatabase(t, s))
		err := schema.Create(t.Context())
		if failing == "DROP TABLE" {
			err = schema.Drop(t.Context())
		}
		if !errors.Is(err, errDown) {
			t.Errorf("%s: err = %v", failing, err)
		}
	}
}
