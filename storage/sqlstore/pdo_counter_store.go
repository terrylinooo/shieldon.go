package sqlstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
)

const maxName = 191

// CounterStore is a contracts.CounterStore in a SQL database, shared by
// every process that uses the same database (PHP PdoCounterStore).
//
// Increment is one atomic upsert: PostgreSQL returns the new value with
// RETURNING, MySQL through LAST_INSERT_ID(expr) on the same connection
// (the store takes one connection from the pool for the two statements),
// SQLite reads it back in the upsert's transaction. Touch is three short
// statements; none of them scans more than the pool it touches.
//
// Members are stored as SHA-256 hashes, so session ids never reach the
// database. Keys and pool names longer than a column are hashed too.
// Expired rows are skipped when read and deleted by Prune, which belongs
// in a scheduled job, not on the request path.
type CounterStore struct {
	db    *Database
	clock contracts.Clock
}

var _ contracts.CounterStore = (*CounterStore)(nil)

// NewCounterStore returns a store in db reading the time from c
// (clock.System when nil).
func NewCounterStore(db *Database, c contracts.Clock) *CounterStore {
	if c == nil {
		c = clock.System{}
	}
	return &CounterStore{db: db, clock: c}
}

// Increment adds one to a counter and returns the new value.
func (s *CounterStore) Increment(ctx context.Context, key string, ttl int) (int, error) {
	if err := storeerr.CheckTTL(ttl); err != nil {
		return 0, err
	}
	now := s.now()
	table := s.db.table("counters")
	params := []any{counterName(key), now + int64(ttl), now, now}
	var value int64
	var err error
	switch s.db.dialect {
	case enums.DialectMySQL:
		// LAST_INSERT_ID(expr) hands the value to this connection's next
		// LAST_INSERT_ID() call, so the upsert and its result stay atomic.
		// VALUES(col): see enums.Dialect.Upsert.
		err = s.db.pinned(ctx, func(on *Database) error {
			if _, err := on.Exec(ctx, "INSERT INTO "+table+` (name, value, expires_at) VALUES (?, LAST_INSERT_ID(1), ?)
                ON DUPLICATE KEY UPDATE
                    value = LAST_INSERT_ID(IF(expires_at <= ?, 1, value + 1)),
                    expires_at = IF(expires_at <= ?, VALUES(expires_at), expires_at)`, params...); err != nil {
				return err
			}
			value, err = on.Int(ctx, "SELECT LAST_INSERT_ID()")
			return err
		})
	case enums.DialectPostgreSQL:
		value, err = s.db.Int(ctx, counterUpsert(table)+" RETURNING value", params...)
	default:
		// SQLite before 3.35 has no RETURNING. The upsert takes the write
		// lock, so the read in the same transaction sees exactly its
		// result.
		err = s.db.Atomically(ctx, func(tx *Database) error {
			if _, err := tx.Exec(ctx, counterUpsert(table), params...); err != nil {
				return err
			}
			value, err = tx.Int(ctx, "SELECT value FROM "+table+" WHERE name = ?", params[0])
			return err
		})
	}
	return int(value), err
}

// counterUpsert is the increment of PostgreSQL and SQLite. Unqualified
// columns in DO UPDATE are ambiguous, so they are qualified.
func counterUpsert(table string) string {
	return "INSERT INTO " + table + ` (name, value, expires_at) VALUES (?, 1, ?)
            ON CONFLICT (name) DO UPDATE SET
                value = CASE WHEN ` + table + `.expires_at <= ? THEN 1 ELSE ` + table + `.value + 1 END,
                expires_at = CASE WHEN ` + table + `.expires_at <= ? THEN excluded.expires_at ELSE ` + table + `.expires_at END`
}

// Get returns the value of a counter, or zero when it is missing or
// expired.
func (s *CounterStore) Get(ctx context.Context, key string) (int, error) {
	value, err := s.db.Int(ctx, "SELECT value FROM "+s.db.table("counters")+" WHERE name = ? AND expires_at > ?", counterName(key), s.now())
	return int(value), err
}

// Forget deletes a counter.
func (s *CounterStore) Forget(ctx context.Context, key string) error {
	_, err := s.db.Exec(ctx, "DELETE FROM "+s.db.table("counters")+" WHERE name = ?", counterName(key))
	return err
}

// Touch marks member as present in pool and returns its position.
//
// Three statements, deliberately not one transaction: on MySQL two members
// joining the same pool would take gap locks on the DELETE and deadlock on
// the INSERT. Each statement is atomic, so the only race is a position off
// by one while others join (see contracts.CounterStore).
func (s *CounterStore) Touch(ctx context.Context, pool, member string, ttl int) (int, error) {
	if err := storeerr.CheckTTL(ttl); err != nil {
		return 0, err
	}
	now := s.now()
	table := s.db.table("pool_members")
	pool = counterName(pool)
	sum := sha256.Sum256([]byte(member))
	hash := hex.EncodeToString(sum[:])

	// A member back after expiring joins at the end: drop its old row, so
	// the upsert below inserts a new one with a new id.
	if _, err := s.db.Exec(ctx, "DELETE FROM "+table+" WHERE pool = ? AND member = ? AND seen_at < ?", pool, hash, now-int64(ttl)); err != nil {
		return 0, err
	}
	upsert := s.db.dialect.Upsert(table, []string{"pool", "member", "seen_at", "expires_at"}, []string{"pool", "member"}, []string{"seen_at", "expires_at"})
	if _, err := s.db.Exec(ctx, upsert, pool, hash, now, now+int64(ttl)); err != nil {
		return 0, err
	}
	// Ids grow with arrival, so the position is the number of members
	// still present that arrived no later than this one.
	position, err := s.db.Int(ctx, "SELECT COUNT(*) FROM "+table+` WHERE pool = ? AND seen_at >= ?
                AND id <= (SELECT id FROM `+table+" WHERE pool = ? AND member = ?)", pool, now-int64(ttl), pool, hash)
	return int(position), err
}

// ForgetPool removes every member of a pool.
func (s *CounterStore) ForgetPool(ctx context.Context, pool string) error {
	_, err := s.db.Exec(ctx, "DELETE FROM "+s.db.table("pool_members")+" WHERE pool = ?", counterName(pool))
	return err
}

// Prune deletes expired counters and pool members and returns how many
// rows it deleted. A pool member expires ttl seconds after its last touch.
func (s *CounterStore) Prune(ctx context.Context) (int, error) {
	now := s.now()
	counters, err := s.db.affected(ctx, "DELETE FROM "+s.db.table("counters")+" WHERE expires_at <= ?", now)
	if err != nil {
		return 0, err
	}
	members, err := s.db.affected(ctx, "DELETE FROM "+s.db.table("pool_members")+" WHERE expires_at < ?", now)
	return counters + members, err
}

// counterName hashes a key or pool name longer than its column.
func counterName(name string) string {
	if len(name) <= maxName {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (s *CounterStore) now() int64 { return s.clock.Now().Unix() }
