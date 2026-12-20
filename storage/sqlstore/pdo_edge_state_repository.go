package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/edgestate"
)

var edgeSyncColumns = []string{"name", "provider", "synced_at", "added", "removed", "unchanged", "duplicates", "over_cap", "held", "excluded", "error"}

// EdgeStateRepository is an edge.StateRepository in a SQL database: one
// row per provider in "edge_syncs", one per entry a provider holds in
// "edge_entries" (PHP PdoEdgeStateRepository).
//
// The entries are brought to the new set by their difference, so a run
// that changed nothing writes nothing but its summary.
type EdgeStateRepository struct{ db *Database }

var _ edge.StateRepository = (*EdgeStateRepository)(nil)

// NewEdgeStateRepository returns a repository in db.
func NewEdgeStateRepository(db *Database) *EdgeStateRepository {
	return &EdgeStateRepository{db: db}
}

// Record keeps result as its provider's last run, in one transaction.
func (r *EdgeStateRepository) Record(ctx context.Context, result edge.SyncResult, at time.Time) error {
	if err := edgestate.CheckName(result.Name); err != nil {
		return err
	}
	if result.DryRun {
		return nil
	}
	record := edge.SyncRecordFromResult(result, at)
	var held any
	if record.Held != nil {
		held = int64(*record.Held)
	}
	upsert := r.db.dialect.Upsert(r.db.table("edge_syncs"), edgeSyncColumns, []string{"name"}, edgeSyncColumns[1:])
	return r.db.Atomically(ctx, func(tx *Database) error {
		if _, err := tx.Exec(ctx, upsert,
			record.Name, record.Provider, record.SyncedAt.Unix(), int64(record.Added), int64(record.Removed), int64(record.Unchanged),
			int64(record.Duplicates), int64(record.OverCap), held, edgestate.EncodeExcluded(record.Excluded), nullableText(record.Error),
		); err != nil {
			return err
		}
		if result.Held == nil {
			return nil
		}
		return replaceHeld(ctx, tx, record.Name, result.Held)
	})
}

// Syncs returns the last run of each provider, by name.
func (r *EdgeStateRepository) Syncs(ctx context.Context) ([]edge.SyncRecord, error) {
	rows, err := r.db.Query(ctx, fmt.Sprintf("SELECT %s FROM %s ORDER BY name", strings.Join(edgeSyncColumns, ", "), r.db.table("edge_syncs")))
	if err != nil {
		return nil, err
	}
	return collect(rows, scanSyncRecord)
}

// Holders tells which providers held each of cidrs.
func (r *EdgeStateRepository) Holders(ctx context.Context, cidrs []string) (map[string][]string, error) {
	holders := map[string][]string{}
	for chunk := range slices.Chunk(unique(cidrs), edgestate.Chunk) {
		rows, err := r.db.Query(ctx, fmt.Sprintf("SELECT name, cidr FROM %s WHERE cidr IN (%s)", r.db.table("edge_entries"), marks(len(chunk))), anys(chunk)...)
		if err != nil {
			return nil, err
		}
		pairs, err := collect(rows, func(rows *sql.Rows) ([2]string, error) {
			var pair [2]string
			return pair, rows.Scan(&pair[0], &pair[1])
		})
		if err != nil {
			return nil, err
		}
		for _, pair := range pairs {
			holders[pair[1]] = append(holders[pair[1]], pair[0])
		}
	}
	return edgestate.Sorted(holders), nil
}

// Entries returns a page of the entries name held, sorted by CIDR.
func (r *EdgeStateRepository) Entries(ctx context.Context, name, search string, limit, offset int) ([]string, error) {
	where, args, ok := matching(name, search)
	if !ok {
		return []string{}, nil
	}
	rows, err := r.db.Query(ctx, fmt.Sprintf("SELECT cidr FROM %s WHERE %s ORDER BY cidr LIMIT %d OFFSET %d",
		r.db.table("edge_entries"), where, max(0, limit), max(0, offset)), args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanString)
}

// CountEntries returns how many entries Entries has for name and search.
func (r *EdgeStateRepository) CountEntries(ctx context.Context, name, search string) (int, error) {
	where, args, ok := matching(name, search)
	if !ok {
		return 0, nil
	}
	n, err := r.db.Int(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", r.db.table("edge_entries"), where), args...)
	return int(n), err
}

// matching returns the condition for name's entries containing search,
// and false when nothing matches.
func matching(name, search string) (string, []any, bool) {
	search, ok := edgestate.Search(search)
	switch {
	case !ok:
		return "", nil, false
	case search == "":
		return "name = ?", []any{name}, true
	default:
		return "name = ? AND cidr LIKE ?", []any{name, "%" + search + "%"}, true
	}
}

// KeepOnly forgets every provider but names, in one transaction.
func (r *EdgeStateRepository) KeepOnly(ctx context.Context, names []string) error {
	names = unique(names)
	return r.db.Atomically(ctx, func(tx *Database) error {
		for _, table := range []string{"edge_syncs", "edge_entries"} {
			query := "DELETE FROM " + tx.table(table)
			if len(names) > 0 {
				query += " WHERE name NOT IN (" + marks(len(names)) + ")"
			}
			if _, err := tx.Exec(ctx, query, anys(names)...); err != nil {
				return err
			}
		}
		return nil
	})
}

func replaceHeld(ctx context.Context, tx *Database, name string, held []string) error {
	table := tx.table("edge_entries")
	rows, err := tx.Query(ctx, "SELECT cidr FROM "+table+" WHERE name = ?", name)
	if err != nil {
		return err
	}
	stored, err := collect(rows, scanString)
	if err != nil {
		return err
	}
	remove, insert := edgestate.Diff(stored, held)
	for chunk := range slices.Chunk(remove, edgestate.Chunk) {
		if _, err := tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE name = ? AND cidr IN (%s)", table, marks(len(chunk))),
			append([]any{name}, anys(chunk)...)...); err != nil {
			return err
		}
	}
	for chunk := range slices.Chunk(insert, edgestate.Chunk) {
		args := make([]any, 0, 2*len(chunk))
		for _, cidr := range chunk {
			args = append(args, name, cidr)
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s (name, cidr) VALUES %s", table,
			strings.TrimSuffix(strings.Repeat("(?, ?), ", len(chunk)), ", ")), args...); err != nil {
			return err
		}
	}
	return nil
}

func scanSyncRecord(rows *sql.Rows) (edge.SyncRecord, error) {
	var rec edge.SyncRecord
	var syncedAt, added, removed, unchanged, duplicates, overCap int64
	var held sql.NullInt64
	var excluded string
	var failure sql.NullString
	if err := rows.Scan(&rec.Name, &rec.Provider, &syncedAt, &added, &removed, &unchanged, &duplicates, &overCap, &held, &excluded, &failure); err != nil {
		return rec, err
	}
	rec.SyncedAt = clock.At(syncedAt)
	rec.Added, rec.Removed, rec.Unchanged, rec.Duplicates, rec.OverCap = int(added), int(removed), int(unchanged), int(duplicates), int(overCap)
	rec.Excluded = edgestate.DecodeExcluded(excluded)
	rec.Error = failure.String
	if held.Valid {
		n := int(held.Int64)
		rec.Held = &n
	}
	return rec, nil
}

func scanString(rows *sql.Rows) (string, error) {
	var s string
	return s, rows.Scan(&s)
}

// unique returns list without repeats, in the order of first appearance.
func unique(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func anys(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}
