package panel

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// SQLAuditStore keeps the audit log in the panel_audit table of SQLSchema,
// so every server of an app writes one log and the Audit log page reads
// it. Safe for concurrent use.
//
// Before and After are stored as JSON objects; a damaged one reads as
// none. Numbers in them come back as json.Number, which encodes as it was
// stored.
type SQLAuditStore struct {
	db      *sqlstore.Database
	table   string
	columns string
}

var _ AuditStore = (*SQLAuditStore)(nil)

// NewSQLAuditStore returns a store in db, whose tables SQLSchema creates.
func NewSQLAuditStore(db *sqlstore.Database) *SQLAuditStore {
	return &SQLAuditStore{
		db:      db,
		table:   quoted(db, auditTable),
		columns: "actor_type, actor_id, actor_name, event, resource, target, before_json, after_json, ip, user_agent, created_at",
	}
}

// Record implements AuditLog.
func (s *SQLAuditStore) Record(ctx context.Context, entry AuditEntry) error {
	_, err := s.db.Exec(ctx, "INSERT INTO "+s.table+" ("+s.columns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		string(entry.ActorType), nullText(entry.ActorID), entry.ActorName, entry.Event, entry.Resource, nullText(entry.Target),
		object(entry.Before), object(entry.After), nullText(entry.IP), nullText(entry.UserAgent), entry.At.Unix())
	return err
}

// Query implements AuditStore: newest first, by created_at then id.
func (s *SQLAuditStore) Query(ctx context.Context, q AuditQuery) ([]AuditEntry, error) {
	where, args := s.where(q)
	query := "SELECT id, " + s.columns + " FROM " + s.table + where + " ORDER BY created_at DESC, id DESC"
	switch {
	case q.Limit > 0:
		query += " LIMIT ? OFFSET ?"
		args = append(args, int64(q.Limit), int64(max(q.Offset, 0)))
	case q.Offset > 0:
		// Every dialect takes an OFFSET only after a LIMIT.
		query += " LIMIT ? OFFSET ?"
		args = append(args, int64(1)<<62, int64(q.Offset))
	}
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanAll(rows, scanAudit)
}

// Count implements AuditStore.
func (s *SQLAuditStore) Count(ctx context.Context, q AuditQuery) (int, error) {
	where, args := s.where(q)
	n, err := s.db.Int(ctx, "SELECT COUNT(*) FROM "+s.table+where, args...)
	return int(n), err
}

// Prune implements AuditStore: one DELETE through the index on
// created_at.
func (s *SQLAuditStore) Prune(ctx context.Context, before time.Time) (int, error) {
	res, err := s.db.Exec(ctx, "DELETE FROM "+s.table+" WHERE created_at < ?", before.Unix())
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// likeEscape escapes the actor's text for LIKE ... ESCAPE '!', a character
// every dialect takes as written.
var likeEscape = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (s *SQLAuditStore) where(q AuditQuery) (string, []any) {
	var conditions []string
	var args []any
	if q.Actor != "" {
		conditions = append(conditions, "LOWER(actor_name) LIKE ? ESCAPE '!'")
		args = append(args, "%"+likeEscape.Replace(strings.ToLower(q.Actor))+"%")
	}
	if q.Resource != "" {
		conditions = append(conditions, "resource = ?")
		args = append(args, q.Resource)
	}
	if q.Event != "" {
		conditions = append(conditions, "event = ?")
		args = append(args, q.Event)
	}
	if !q.Since.IsZero() {
		conditions = append(conditions, "created_at >= ?")
		args = append(args, q.Since.Unix())
	}
	if !q.Until.IsZero() {
		conditions = append(conditions, "created_at < ?")
		args = append(args, q.Until.Unix())
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

// object is details as stored: a JSON object, or NULL for none.
func object(details map[string]any) any {
	if details == nil {
		return nil
	}
	// Details are JSON values: they always encode.
	data, _ := json.Marshal(details)
	return string(data)
}

// details reads a stored JSON object; NULL or damaged text is none.
func details(stored sql.NullString) map[string]any {
	if !stored.Valid {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(stored.String)))
	decoder.UseNumber()
	var v map[string]any
	if decoder.Decode(&v) != nil {
		return nil
	}
	return v
}

func scanAudit(rows *sql.Rows) (AuditEntry, error) {
	var (
		e                                      AuditEntry
		actorType                              string
		actorID, target, before, after, ip, ua sql.NullString
		at                                     int64
	)
	err := rows.Scan(&e.ID, &actorType, &actorID, &e.ActorName, &e.Event, &e.Resource, &target, &before, &after, &ip, &ua, &at)
	// A type this store does not know reads as a guest, as PHP's
	// AuditActorType::tryFrom(...) ?? Guest.
	e.ActorType = enums.AuditActorTypeGuest
	if known, ok := enums.ParseAuditActorType(actorType); ok {
		e.ActorType = known
	}
	e.ActorID, e.Target, e.IP, e.UserAgent = actorID.String, target.String, ip.String, ua.String
	e.Before, e.After = details(before), details(after)
	e.At = clock.At(at)
	return e, err
}
