package integration_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storetest"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// engines are the servers the tests run on: the dialect, the database/sql
// driver and the environment variable holding its DSN.
var engines = []struct {
	dialect enums.Dialect
	driver  string
	env     string
}{
	{enums.DialectMySQL, "mysql", "SHIELDON_TEST_MYSQL_DSN"},
	{enums.DialectPostgreSQL, "postgres", "SHIELDON_TEST_POSTGRES_DSN"},
}

func TestSQLStoresOnRealEngines(t *testing.T) {
	for _, engine := range engines {
		t.Run(string(engine.dialect), func(t *testing.T) {
			dsn := os.Getenv(engine.env)
			if dsn == "" {
				if os.Getenv("SHIELDON_TEST_ENGINES_REQUIRED") != "" {
					t.Fatalf("%s is not set", engine.env) // CI: never pass by skipping
				}
				t.Skipf("%s is not set", engine.env)
			}
			db, err := sql.Open(engine.driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			if err := db.PingContext(t.Context()); err != nil {
				t.Fatalf("%s: %v", engine.env, err)
			}
			fresh := func(t *testing.T) *sqlstore.Database { return freshTables(t, db, engine.dialect) }

			t.Run("counters", func(t *testing.T) {
				storetest.CounterStore(t, storage.ErrInvalidArgument, func(t *testing.T) (contracts.CounterStore, *clock.Frozen) {
					c := clock.NewFrozenAt(storetest.Start)
					return sqlstore.NewCounterStore(fresh(t), c), c
				})
			})
			t.Run("rules", func(t *testing.T) {
				storetest.RuleRepository(t, storage.ErrInvalidArgument, func(t *testing.T) (rules.RuleRepository, *clock.Frozen) {
					c := clock.NewFrozenAt(storetest.Start)
					return sqlstore.NewRuleRepository(fresh(t), c), c
				})
			})
			t.Run("logs", func(t *testing.T) {
				storetest.LogRepository(t, storage.ErrInvalidArgument, func(t *testing.T) logs.Repository {
					return sqlstore.NewLogRepository(fresh(t))
				})
			})
			t.Run("settings", func(t *testing.T) {
				storetest.SettingsRepository(t, storage.ErrInvalidArgument, func(t *testing.T) contracts.SettingsRepository {
					return sqlstore.NewSettingsRepository(fresh(t))
				})
			})
			t.Run("edge state", func(t *testing.T) {
				storetest.EdgeStateRepository(t, func(t *testing.T) edge.StateRepository {
					return sqlstore.NewEdgeStateRepository(fresh(t))
				})
			})
			t.Run("creates its tables idempotently", func(t *testing.T) {
				d := fresh(t)
				c := clock.NewFrozenAt(storetest.Start)
				repo := sqlstore.NewRuleRepository(d, c)
				rule, _ := rules.Allow("192.0.2.1", c.Now(), time.Time{})
				if err := repo.Save(t.Context(), rule); err != nil {
					t.Fatal(err)
				}
				if err := sqlstore.NewSchema(d).Create(t.Context()); err != nil {
					t.Fatal(err)
				}
				if n, err := repo.Count(t.Context(), ""); n != 1 || err != nil {
					t.Errorf("count = %d %v", n, err)
				}
			})
		})
	}
}

// freshTables creates the tables under a prefix of their own on db and
// drops them when t ends.
func freshTables(t *testing.T, db *sql.DB, dialect enums.Dialect) *sqlstore.Database {
	t.Helper()
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	d, err := sqlstore.NewDatabase(db, dialect, "it"+hex.EncodeToString(random)+"_")
	if err != nil {
		t.Fatal(err)
	}
	schema := sqlstore.NewSchema(d)
	t.Cleanup(func() {
		// t.Context() is already cancelled when cleanups run.
		if err := schema.Drop(context.Background()); err != nil {
			t.Errorf("dropping the tables: %v", err)
		}
	})
	if err := schema.Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	return d
}
