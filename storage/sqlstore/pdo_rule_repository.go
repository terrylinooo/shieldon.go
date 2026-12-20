package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

var ruleColumns = []string{"ip", "type", "reason", "created_at", "expires_at", "attempts", "last_attempt_at"}

// RuleRepository is a rules.RuleRepository in a SQL database (PHP
// PdoRuleRepository). Find is one primary key lookup.
type RuleRepository struct {
	db    *Database
	clock contracts.Clock
}

var _ rules.RuleRepository = (*RuleRepository)(nil)

// NewRuleRepository returns a repository in db reading the time from c
// (clock.System when nil).
func NewRuleRepository(db *Database, c contracts.Clock) *RuleRepository {
	if c == nil {
		c = clock.System{}
	}
	return &RuleRepository{db: db, clock: c}
}

func (r *RuleRepository) table() string { return r.db.table("rules") }
func (r *RuleRepository) now() int64    { return r.clock.Now().Unix() }

func (r *RuleRepository) selectRules(ctx context.Context, query string, args ...any) ([]rules.Rule, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanRule)
}

// Find returns the active rule for ip, or nil.
func (r *RuleRepository) Find(ctx context.Context, ip string) (*rules.Rule, error) {
	found, err := r.selectRules(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE ip = ? AND %s", strings.Join(ruleColumns, ", "), r.table(), ruleSQLActive), ip, r.now())
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// Save stores rule, replacing any rule for the same address. It refuses
// the zero Rule with an error wrapping storage.ErrInvalidArgument.
func (r *RuleRepository) Save(ctx context.Context, rule rules.Rule) error {
	if rule.IsZero() {
		return storeerr.ZeroRule()
	}
	_, err := r.db.Exec(ctx, r.db.dialect.Upsert(r.table(), ruleColumns, []string{"ip"}, ruleColumns[1:]),
		rule.IP(), string(rule.Type()), string(rule.Reason()), rule.CreatedAt().Unix(),
		nullableUnix(rule.ExpiresAt()), int64(rule.Attempts()), nullableUnix(rule.LastAttemptAt()))
	return err
}

// Delete deletes the rule for ip, when it is of one of types (any type when
// none are given).
func (r *RuleRepository) Delete(ctx context.Context, ip string, types ...enums.RuleType) (bool, error) {
	query := "DELETE FROM " + r.table() + " WHERE ip = ?"
	args := []any{ip}
	if len(types) > 0 {
		query += " AND type IN (" + marks(len(types)) + ")"
		for _, t := range types {
			args = append(args, string(t))
		}
	}
	n, err := r.db.affected(ctx, query, args...)
	return n > 0, err
}

// RecordAttempt counts one more attempt of an active rule, atomically.
func (r *RuleRepository) RecordAttempt(ctx context.Context, ip string, within, resetAfter int) (int, error) {
	now := r.now()
	update := ruleSQLRecordAttempt(r.table())
	params := ruleSQLRecordAttemptParams(ip, now, within, resetAfter)
	if r.db.dialect == enums.DialectPostgreSQL {
		attempts, err := r.db.Int(ctx, update+" RETURNING attempts", params...)
		return int(attempts), err
	}
	var attempts int64
	err := r.db.Atomically(ctx, func(tx *Database) error {
		if _, err := tx.Exec(ctx, update, params...); err != nil {
			return err
		}
		// The update holds the row lock until commit, so this reads its
		// result.
		var err error
		attempts, err = tx.Int(ctx, fmt.Sprintf("SELECT attempts FROM %s WHERE ip = ? AND %s", r.table(), ruleSQLActive), ip, now)
		return err
	})
	return int(attempts), err
}

// Escalate turns the active temporary ban of ip into a permanent one.
func (r *RuleRepository) Escalate(ctx context.Context, ip string) (bool, error) {
	n, err := r.db.affected(ctx, ruleSQLEscalate(r.table()), ruleSQLEscalateParams(ip, r.now())...)
	return n > 0, err
}

// Lift deletes the active temporary ban of ip.
func (r *RuleRepository) Lift(ctx context.Context, ip string) (bool, error) {
	n, err := r.db.affected(ctx, fmt.Sprintf("DELETE FROM %s WHERE ip = ? AND type = ? AND %s", r.table(), ruleSQLActive),
		ip, string(enums.RuleTypeTemporaryDeny), r.now())
	return n > 0, err
}

// List returns active rules of ruleType ("" for any), newest first.
func (r *RuleRepository) List(ctx context.Context, ruleType enums.RuleType, limit, offset int) ([]rules.Rule, error) {
	if err := storage.CheckPaging(limit, offset); err != nil {
		return nil, err
	}
	where, args := r.filter(ruleType)
	return r.selectRules(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s ORDER BY created_at DESC, ip ASC LIMIT %d OFFSET %d",
		strings.Join(ruleColumns, ", "), r.table(), where, limit, offset), args...)
}

// Count returns the number of active rules of ruleType ("" for any).
func (r *RuleRepository) Count(ctx context.Context, ruleType enums.RuleType) (int, error) {
	where, args := r.filter(ruleType)
	n, err := r.db.Int(ctx, "SELECT COUNT(*) FROM "+r.table()+" WHERE "+where, args...)
	return int(n), err
}

// EdgeBans returns the bans the edge firewalls get, newest first, paged by
// key.
func (r *RuleRepository) EdgeBans(ctx context.Context, manual bool, limit int, after *rules.Rule) ([]rules.Rule, error) {
	if err := storage.CheckPaging(limit, 0); err != nil {
		return nil, err
	}
	where, args := r.filter(enums.RuleTypeDeny)
	if manual {
		where += " AND reason = ?"
	} else {
		where += " AND reason <> ? AND expires_at IS NULL"
	}
	args = append(args, string(enums.ReasonManualBan))
	if after != nil {
		where += " AND (created_at < ? OR (created_at = ? AND ip > ?))"
		at := after.CreatedAt().Unix()
		args = append(args, at, at, after.IP())
	}
	return r.selectRules(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s ORDER BY created_at DESC, ip ASC LIMIT %d",
		strings.Join(ruleColumns, ", "), r.table(), where, limit), args...)
}

// CountEdgeBans returns the number of rules EdgeBans gives, both kinds.
func (r *RuleRepository) CountEdgeBans(ctx context.Context) (int, error) {
	where, args := r.filter(enums.RuleTypeDeny)
	n, err := r.db.Int(ctx, "SELECT COUNT(*) FROM "+r.table()+" WHERE "+where+" AND (reason = ? OR expires_at IS NULL)",
		append(args, string(enums.ReasonManualBan))...)
	return int(n), err
}

// Prune deletes every rule that expired at or before cutoff.
func (r *RuleRepository) Prune(ctx context.Context, cutoff time.Time) (int, error) {
	return r.db.affected(ctx, "DELETE FROM "+r.table()+" WHERE expires_at IS NOT NULL AND expires_at <= ?", cutoff.Unix())
}

func (r *RuleRepository) filter(ruleType enums.RuleType) (string, []any) {
	if ruleType == "" {
		return ruleSQLActive, []any{r.now()}
	}
	return ruleSQLActive + " AND type = ?", []any{r.now(), string(ruleType)}
}

func scanRule(rows *sql.Rows) (rules.Rule, error) {
	var ip, ruleType, reason string
	var createdAt, attempts int64
	var expiresAt, lastAttemptAt sql.NullInt64
	if err := rows.Scan(&ip, &ruleType, &reason, &createdAt, &expiresAt, &attempts, &lastAttemptAt); err != nil {
		return rules.Rule{}, err
	}
	t, okType := enums.ParseRuleType(ruleType)
	why, okReason := enums.ParseReason(reason)
	if !okType || !okReason {
		return rules.Rule{}, corrupt("rule %s has type %q and reason %q", ip, ruleType, reason)
	}
	rule, err := rules.NewRule(ip, t, why, clock.At(createdAt), nullableTime(expiresAt), int(attempts), nullableTime(lastAttemptAt))
	if err != nil {
		return rules.Rule{}, corrupt("rule %s: %v", ip, err)
	}
	return rule, nil
}

// nullableUnix is t as Unix seconds, or nil (NULL) for the zero time.
func nullableUnix(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Unix()
}

// nullableTime is the time of a nullable Unix seconds column (the zero
// time for NULL).
func nullableTime(v sql.NullInt64) time.Time {
	if !v.Valid {
		return time.Time{}
	}
	return clock.At(v.Int64)
}
