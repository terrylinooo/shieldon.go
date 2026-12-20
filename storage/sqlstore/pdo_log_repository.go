package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
	"github.com/terrylinooo/shieldon.go/logs"
)

var logColumns = []string{"ip", "action", "reason", "detail", "method", "path", "user_agent", "occurred_at"}

// LogRepository is a logs.Repository in a SQL database (PHP
// PdoLogRepository).
type LogRepository struct{ db *Database }

var _ logs.Repository = (*LogRepository)(nil)

// NewLogRepository returns a repository in db.
func NewLogRepository(db *Database) *LogRepository { return &LogRepository{db: db} }

func (r *LogRepository) table() string { return r.db.table("logs") }

// Append stores an entry; the database assigns its id. It refuses the
// zero Entry with an error wrapping storage.ErrInvalidArgument.
func (r *LogRepository) Append(ctx context.Context, e logs.Entry) error {
	if e.IsZero() {
		return storeerr.ZeroEntry()
	}
	_, err := r.db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", r.table(), strings.Join(logColumns, ", "), marks(len(logColumns))),
		e.IP(), string(e.Action()), nullableText(string(e.Reason())), nullableText(e.Detail()),
		e.Method(), e.Path(), e.UserAgent(), e.OccurredAt().Unix())
	return err
}

// Query returns the matching entries, newest first, with their ids.
func (r *LogRepository) Query(ctx context.Context, q logs.Query) ([]logs.Entry, error) {
	where, args := logFilter(q)
	rows, err := r.db.Query(ctx, fmt.Sprintf("SELECT id, %s FROM %s WHERE %s ORDER BY occurred_at DESC, id DESC LIMIT %d OFFSET %d",
		strings.Join(logColumns, ", "), r.table(), where, q.Limit(), q.Offset()), args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanEntry)
}

// Count returns the number of matching entries.
func (r *LogRepository) Count(ctx context.Context, q logs.Query) (int, error) {
	where, args := logFilter(q)
	n, err := r.db.Int(ctx, "SELECT COUNT(*) FROM "+r.table()+" WHERE "+where, args...)
	return int(n), err
}

// Prune deletes the entries that occurred before cutoff.
func (r *LogRepository) Prune(ctx context.Context, cutoff time.Time) (int, error) {
	return r.db.affected(ctx, "DELETE FROM "+r.table()+" WHERE occurred_at < ?", cutoff.Unix())
}

func logFilter(q logs.Query) (string, []any) {
	conditions := []string{"1 = 1"}
	var args []any
	add := func(condition string, set bool, value any) {
		if set {
			conditions = append(conditions, condition)
			args = append(args, value)
		}
	}
	add("ip = ?", q.IP() != "", q.IP())
	add("action = ?", q.Action() != "", string(q.Action()))
	add("reason = ?", q.Reason() != "", string(q.Reason()))
	add("occurred_at >= ?", !q.Since().IsZero(), q.Since().Unix())
	add("occurred_at < ?", !q.Until().IsZero(), q.Until().Unix())
	return strings.Join(conditions, " AND "), args
}

func scanEntry(rows *sql.Rows) (logs.Entry, error) {
	var id, occurredAt int64
	var ip, action, method, path, userAgent string
	var reason, detail sql.NullString
	if err := rows.Scan(&id, &ip, &action, &reason, &detail, &method, &path, &userAgent, &occurredAt); err != nil {
		return logs.Entry{}, err
	}
	a, okAction := enums.ParseAction(action)
	why, okReason := enums.ParseReason(reason.String)
	if !okAction || (reason.Valid && !okReason) {
		return logs.Entry{}, corrupt("log entry %d has action %q and reason %q", id, action, reason.String)
	}
	entry, err := logs.NewEntry(ip, a, why, clock.At(occurredAt),
		logs.WithDetail(detail.String), logs.WithMethod(method), logs.WithPath(path), logs.WithUserAgent(userAgent), logs.WithEntryID(id))
	if err != nil {
		return logs.Entry{}, corrupt("log entry %d: %v", id, err)
	}
	return entry, nil
}

// nullableText is s, or nil (NULL) for "".
func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}
