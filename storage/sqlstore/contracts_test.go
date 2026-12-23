package sqlstore_test

// tests/Core/Storage/PdoStoresTest.php.

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/sqltest"
	"github.com/terrylinooo/shieldon.go/internal/storetest"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func TestSQLStores(t *testing.T) {
	for _, dialect := range dialects {
		t.Run(string(dialect), func(t *testing.T) {
			t.Run("counters", func(t *testing.T) {
				storetest.CounterStore(t, storage.ErrInvalidArgument, func(t *testing.T) (contracts.CounterStore, *clock.Frozen) {
					c := clock.NewFrozenAt(storetest.Start)
					return sqlstore.NewCounterStore(newDatabase(t, dialect), c), c
				})
			})
			t.Run("rules", func(t *testing.T) {
				storetest.RuleRepository(t, storage.ErrInvalidArgument, func(t *testing.T) (rules.RuleRepository, *clock.Frozen) {
					c := clock.NewFrozenAt(storetest.Start)
					return sqlstore.NewRuleRepository(newDatabase(t, dialect), c), c
				})
			})
			t.Run("logs", func(t *testing.T) {
				storetest.LogRepository(t, storage.ErrInvalidArgument, func(t *testing.T) logs.Repository {
					return sqlstore.NewLogRepository(newDatabase(t, dialect))
				})
			})
			t.Run("settings", func(t *testing.T) {
				storetest.SettingsRepository(t, storage.ErrInvalidArgument, func(t *testing.T) contracts.SettingsRepository {
					return sqlstore.NewSettingsRepository(newDatabase(t, dialect))
				})
			})
			t.Run("edge state", func(t *testing.T) {
				storetest.EdgeStateRepository(t, func(t *testing.T) edge.StateRepository {
					return sqlstore.NewEdgeStateRepository(newDatabase(t, dialect))
				})
			})

			t.Run("reads a stored setting that is not valid JSON as null", func(t *testing.T) {
				d := newDatabase(t, dialect)
				mustExec(t, d, "INSERT INTO "+table(t, d, "settings")+" (name, value) VALUES (?, ?)", "broken", `{"cut off`)
				settings := sqlstore.NewSettingsRepository(d)
				if v, ok, err := settings.Get(t.Context(), "broken"); v != nil || !ok || err != nil {
					t.Errorf("get = %v %v %v", v, ok, err)
				}
				if all, err := settings.All(t.Context()); !reflect.DeepEqual(all, map[string]any{"broken": nil}) || err != nil {
					t.Errorf("all = %v %v", all, err)
				}
			})

			t.Run("creates its tables idempotently", func(t *testing.T) {
				d := newDatabase(t, dialect)
				c := clock.NewFrozenAt(storetest.Start)
				repo := sqlstore.NewRuleRepository(d, c)
				rule, _ := rules.Allow("192.0.2.1", c.Now(), time.Time{})
				if err := repo.Save(t.Context(), rule); err != nil {
					t.Fatal(err)
				}
				sqliteDB, _ := sqlstore.NewDatabase(d.DB(), enums.DialectSQLite, d.Prefix())
				if err := sqlstore.NewSchema(sqliteDB).Create(t.Context()); err != nil {
					t.Fatal(err)
				}
				if n, err := repo.Count(t.Context(), ""); n != 1 || err != nil {
					t.Errorf("count = %d %v", n, err)
				}
			})

			t.Run("adds an index a newer version brings to a table there is", func(t *testing.T) {
				d := newDatabase(t, dialect)
				index, _ := d.Name("rules", "_type_reason_created_at_index")
				mustExec(t, d, "DROP INDEX "+d.Dialect().Quote(index))
				sqliteDB, _ := sqlstore.NewDatabase(d.DB(), enums.DialectSQLite, d.Prefix())
				for range 2 {
					if err := sqlstore.NewSchema(sqliteDB).Create(t.Context()); err != nil {
						t.Fatal(err)
					}
				}
				if n := mustInt(t, d, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?", index); n == 0 {
					t.Error("the index was not added")
				}
			})

			t.Run("stores pool members as hashes, never as given", func(t *testing.T) {
				d := newDatabase(t, dialect)
				store := sqlstore.NewCounterStore(d, clock.NewFrozenAt(storetest.Start))
				if _, err := store.Touch(t.Context(), "p", "secret-session-id", 60); err != nil {
					t.Fatal(err)
				}
				rows, err := d.Query(t.Context(), "SELECT member FROM "+table(t, d, "pool_members"))
				if err != nil {
					t.Fatal(err)
				}
				defer rows.Close()
				var members []string
				for rows.Next() {
					var m string
					_ = rows.Scan(&m)
					members = append(members, m)
				}
				sum := sha256.Sum256([]byte("secret-session-id"))
				if !reflect.DeepEqual(members, []string{hex.EncodeToString(sum[:])}) {
					t.Errorf("members = %v", members)
				}
			})

			t.Run("prunes expired counters and pool members", func(t *testing.T) {
				d := newDatabase(t, dialect)
				c := clock.NewFrozenAt(storetest.Start)
				store := sqlstore.NewCounterStore(d, c)
				ctx := t.Context()
				_, _ = store.Increment(ctx, "short", 10)
				_, _ = store.Increment(ctx, "long", 100)
				_, _ = store.Touch(ctx, "p", "alice", 10)
				_, _ = store.Touch(ctx, "p", "bob", 100)
				c.Advance(10 * time.Second)
				if n, err := store.Prune(ctx); n != 1 || err != nil {
					t.Errorf("prune = %d %v", n, err)
				}
				c.Advance(time.Second)
				if n, err := store.Prune(ctx); n != 1 || err != nil {
					t.Errorf("prune = %d %v", n, err)
				}
				if v, _ := store.Get(ctx, "long"); v != 1 {
					t.Errorf("long = %d", v)
				}
				if p, _ := store.Touch(ctx, "p", "bob", 100); p != 1 {
					t.Errorf("bob = %d", p)
				}
			})

			// An in-memory SQLite database belongs to one connection, so
			// these share a file, as PHP's do.
			t.Run("counts each increment once across connections", func(t *testing.T) {
				db, file := sqltest.OpenSQLite(t)
				first := onDB(t, db, dialect)
				second, _ := sqlstore.NewDatabase(sqltest.Open(t, file), dialect, first.Prefix())
				c := clock.NewFrozenAt(storetest.Start)
				one, two := sqlstore.NewCounterStore(first, c), sqlstore.NewCounterStore(second, c)
				for i := 1; i <= 10; i++ {
					store := two
					if i%2 == 0 {
						store = one
					}
					if got, err := store.Increment(t.Context(), "shared", 60); got != i || err != nil {
						t.Errorf("increment %d = %d %v", i, got, err)
					}
				}
				for i, want := range []int{1, 2, 1} {
					store, member := two, "alice"
					if i == 1 {
						store, member = one, "bob"
					}
					if got, _ := store.Touch(t.Context(), "p", member, 60); got != want {
						t.Errorf("touch %s = %d, want %d", member, got, want)
					}
				}
			})

			t.Run("counts each attempt once across connections", func(t *testing.T) {
				db, file := sqltest.OpenSQLite(t)
				first := onDB(t, db, dialect)
				second, _ := sqlstore.NewDatabase(sqltest.Open(t, file), dialect, first.Prefix())
				c := clock.NewFrozenAt(storetest.Start)
				one, two := sqlstore.NewRuleRepository(first, c), sqlstore.NewRuleRepository(second, c)
				now := c.Now()
				ban, _ := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, now, now.Add(time.Hour))
				if err := one.Save(t.Context(), ban); err != nil {
					t.Fatal(err)
				}
				for i := 1; i <= 10; i++ {
					repo := two
					if i%2 == 0 {
						repo = one
					}
					if got, err := repo.RecordAttempt(t.Context(), "192.0.2.1", 5, 1800); got != i || err != nil {
						t.Errorf("attempt %d = %d %v", i, got, err)
					}
				}
				if found, _ := one.Find(t.Context(), "192.0.2.1"); found == nil || found.Attempts() != 10 {
					t.Errorf("found = %v", found)
				}
			})
		})
	}
}
