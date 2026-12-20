package sqlstore

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
)

// Schema creates and drops the tables of the SQL stores (PHP PdoSchema).
//
// Every statement is idempotent, so Create can run on each deploy. Times
// are Unix timestamps in BIGINT columns, so no database time zone is
// involved. Text that is compared or sorted (IP addresses, keys) uses a
// binary collation, so every database orders it the same way.
type Schema struct{ db *Database }

// NewSchema returns the schema of db's tables.
func NewSchema(db *Database) Schema { return Schema{db: db} }

type index struct {
	suffix  string
	columns []string
	unique  bool
}

type tableDef struct {
	name    string
	columns []string
	indexes []index
}

// Create creates the tables and their indexes that do not exist yet: run
// it again after an upgrade to add the indexes a new version brings to a
// table there is.
func (s Schema) Create(ctx context.Context) error {
	for _, statement := range s.Statements() {
		if _, err := s.db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	if s.db.dialect == enums.DialectMySQL {
		return s.addMissingMySQLIndexes(ctx)
	}
	return nil
}

// Drop drops the tables, in the reverse order of Tables.
func (s Schema) Drop(ctx context.Context) error {
	tables := Tables()
	slices.Reverse(tables)
	for _, table := range tables {
		if _, err := s.db.Exec(ctx, "DROP TABLE IF EXISTS "+s.db.table(table)); err != nil {
			return err
		}
	}
	return nil
}

// Statements returns the statements Create runs (before, on MySQL, adding
// the indexes a table there is lacks).
func (s Schema) Statements() []string {
	var statements []string
	for _, t := range s.tables() {
		statements = append(statements, s.createTable(t)...)
	}
	return statements
}

func (s Schema) tables() []tableDef {
	bigint := "BIGINT"
	if s.db.dialect == enums.DialectSQLite {
		bigint = "INTEGER"
	}
	key := func(length int) string { return fmt.Sprintf("VARCHAR(%d)%s", length, s.binary()) }
	var id string
	switch s.db.dialect {
	case enums.DialectMySQL:
		id = "id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY"
	case enums.DialectPostgreSQL:
		id = "id BIGSERIAL PRIMARY KEY"
	default:
		id = "id INTEGER PRIMARY KEY AUTOINCREMENT"
	}
	return []tableDef{
		{"rules", []string{
			"ip " + key(45) + " NOT NULL PRIMARY KEY",
			"type VARCHAR(16) NOT NULL",
			"reason VARCHAR(32) NOT NULL",
			"created_at " + bigint + " NOT NULL",
			"expires_at " + bigint + " NULL",
			"attempts INTEGER NOT NULL DEFAULT 0",
			"last_attempt_at " + bigint + " NULL",
		}, []index{
			{"_type_created_at_index", []string{"type", "created_at"}, false},
			// RuleRepository.EdgeBans: the manual bans, and the bans for good.
			{"_type_reason_created_at_index", []string{"type", "reason", "created_at"}, false},
			{"_type_expires_at_created_at_index", []string{"type", "expires_at", "created_at"}, false},
			{"_created_at_index", []string{"created_at"}, false},
			{"_expires_at_index", []string{"expires_at"}, false},
		}},
		{"logs", []string{
			id,
			"ip " + key(45) + " NOT NULL",
			"action VARCHAR(16) NOT NULL",
			"reason VARCHAR(32) NULL",
			"detail VARCHAR(255) NULL",
			"method VARCHAR(16) NOT NULL",
			"path VARCHAR(2048) NOT NULL",
			"user_agent VARCHAR(512) NOT NULL",
			"occurred_at " + bigint + " NOT NULL",
		}, []index{
			{"_occurred_at_index", []string{"occurred_at"}, false},
			{"_ip_occurred_at_index", []string{"ip", "occurred_at"}, false},
		}},
		{"settings", []string{
			"name " + key(191) + " NOT NULL PRIMARY KEY",
			"value TEXT NOT NULL",
		}, nil},
		{"counters", []string{
			"name " + key(191) + " NOT NULL PRIMARY KEY",
			"value " + bigint + " NOT NULL",
			"expires_at " + bigint + " NOT NULL",
		}, []index{
			{"_expires_at_index", []string{"expires_at"}, false},
		}},
		{"pool_members", []string{
			id,
			"pool " + key(191) + " NOT NULL",
			"member CHAR(64)" + s.ascii() + " NOT NULL",
			"seen_at " + bigint + " NOT NULL",
			"expires_at " + bigint + " NOT NULL",
		}, []index{
			{"_pool_member_unique", []string{"pool", "member"}, true},
			{"_pool_seen_at_index", []string{"pool", "seen_at"}, false},
			{"_expires_at_index", []string{"expires_at"}, false},
		}},
		{"edge_syncs", []string{
			"name " + key(64) + " NOT NULL PRIMARY KEY",
			"provider VARCHAR(64) NOT NULL",
			"synced_at " + bigint + " NOT NULL",
			"added INTEGER NOT NULL DEFAULT 0",
			"removed INTEGER NOT NULL DEFAULT 0",
			"unchanged INTEGER NOT NULL DEFAULT 0",
			"duplicates INTEGER NOT NULL DEFAULT 0",
			"over_cap INTEGER NOT NULL DEFAULT 0",
			"held INTEGER NULL",
			"excluded TEXT NOT NULL",
			"error TEXT NULL",
		}, nil},
		{"edge_entries", []string{
			id,
			"name " + key(64) + " NOT NULL",
			"cidr " + key(49) + " NOT NULL",
		}, []index{
			{"_name_cidr_unique", []string{"name", "cidr"}, true},
			{"_cidr_index", []string{"cidr"}, false},
		}},
	}
}

// addMissingMySQLIndexes adds the indexes a table there is lacks: MySQL
// has no CREATE INDEX IF NOT EXISTS, and its indexes go inline in CREATE
// TABLE IF NOT EXISTS, which skips a table there is.
func (s Schema) addMissingMySQLIndexes(ctx context.Context) error {
	for _, t := range s.tables() {
		for _, ix := range t.indexes {
			name := s.db.prefix + t.name + ix.suffix
			exists, err := s.db.Int(ctx,
				"SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?",
				s.db.prefix+t.name, name)
			if err != nil {
				return err
			}
			if exists > 0 {
				continue
			}
			if _, err := s.db.Exec(ctx, fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)",
				uniqueWord(ix.unique), s.db.dialect.Quote(name), s.db.table(t.name), strings.Join(ix.columns, ", "))); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s Schema) createTable(t tableDef) []string {
	name := s.db.table(t.name)
	// MySQL has no CREATE INDEX IF NOT EXISTS, so its indexes go inline.
	if s.db.dialect == enums.DialectMySQL {
		columns := slices.Clone(t.columns)
		for _, ix := range t.indexes {
			keyword := "KEY"
			if ix.unique {
				keyword = "UNIQUE KEY"
			}
			columns = append(columns, fmt.Sprintf("%s %s (%s)", keyword, s.db.dialect.Quote(s.db.prefix+t.name+ix.suffix), strings.Join(ix.columns, ", ")))
		}
		return []string{fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n    %s\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
			name, strings.Join(columns, ",\n    "))}
	}
	statements := []string{fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n    %s\n)", name, strings.Join(t.columns, ",\n    "))}
	for _, ix := range t.indexes {
		statements = append(statements, fmt.Sprintf("CREATE %sINDEX IF NOT EXISTS %s ON %s (%s)",
			uniqueWord(ix.unique), s.db.dialect.Quote(s.db.prefix+t.name+ix.suffix), name, strings.Join(ix.columns, ", ")))
	}
	return statements
}

func uniqueWord(unique bool) string {
	if unique {
		return "UNIQUE "
	}
	return ""
}

// ascii keeps pool members, hex SHA-256 hashes, one byte per character on
// MySQL, where utf8mb4 would reserve four: the unique index on (pool,
// member) stays small and within the index length limit of older row
// formats.
func (s Schema) ascii() string {
	if s.db.dialect == enums.DialectMySQL {
		return " CHARACTER SET ascii COLLATE ascii_bin"
	}
	return ""
}

// binary is a collation that compares and sorts bytes. MySQL tables get
// one as their default; SQLite compares bytes already.
func (s Schema) binary() string {
	if s.db.dialect == enums.DialectPostgreSQL {
		return ` COLLATE "C"`
	}
	return ""
}
