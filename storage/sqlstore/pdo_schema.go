package sqlstore

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
)

// Schema creates and drops the tables of the SQL stores (PHP PdoSchema),
// or the tables another package keeps beside them (NewSchemaOf: the admin
// panel's).
//
// Every statement is idempotent, so Create can run on each deploy. Times
// are Unix timestamps in BIGINT columns, so no database time zone is
// involved. Text that is compared or sorted (IP addresses, keys) uses a
// binary collation, so every database orders it the same way.
type Schema struct {
	db *Database
	// own are the tables of NewSchemaOf, when of is set; otherwise the
	// schema is the stores'.
	own []TableDef
	of  bool
}

// NewSchema returns the schema of db's tables.
func NewSchema(db *Database) Schema { return Schema{db: db} }

// TableDef is a table as Schema creates it: CREATE TABLE IF NOT EXISTS
// with its columns, then CREATE INDEX IF NOT EXISTS for each index (inline
// on MySQL, which has no such statement, where Create adds the ones a
// table there is lacks).
type TableDef struct {
	// Name is the table's name without the Database's prefix.
	Name string
	// Columns are the column definitions, as SQL: constants of the
	// caller's code, never input (ColumnTypes gives the types that
	// differ by dialect).
	Columns []string
	Indexes []IndexDef
}

// IndexDef is an index of a TableDef, named after the prefixed table and
// Suffix ("_expires_at_index").
type IndexDef struct {
	Suffix  string
	Columns []string
	Unique  bool
}

var ownNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// NewSchemaOf returns the schema of tables a package keeps beside the
// stores' in db, with db's prefix: Create, Drop and Statements work on
// them as on the stores'. It returns an error wrapping
// storage.ErrInvalidArgument for a table or an index suffix that is not
// lower-case letters, digits and underscores (a table up to 32 of them,
// starting with a letter), or a table name one of Tables has.
func NewSchemaOf(db *Database, tables []TableDef) (Schema, error) {
	for _, t := range tables {
		if !ownNamePattern.MatchString(t.Name) || slices.Contains(Tables(), t.Name) {
			return Schema{}, storeerr.Invalid(`"%s" cannot name a table of its own: use up to 32 lower-case letters, digits and underscores, starting with a letter, and none of the stores' names.`, t.Name)
		}
		for _, ix := range t.Indexes {
			if !suffixPattern.MatchString(ix.Suffix) {
				return Schema{}, storeerr.Invalid(`"%s" cannot end an index name: use an underscore and up to 32 lower-case letters, digits and underscores.`, ix.Suffix)
			}
		}
	}
	return Schema{db: db, own: slices.Clone(tables), of: true}, nil
}

var suffixPattern = regexp.MustCompile(`^_[a-z0-9_]{1,32}$`)

// ColumnTypes are the column types that differ by dialect, as the
// stores' own tables use them.
type ColumnTypes struct {
	// BigInt is BIGINT (INTEGER on SQLite, its 64-bit integer).
	BigInt string
	// ID is a whole column definition: id, an auto-incremented 64-bit
	// primary key.
	ID string
	// Binary follows a VARCHAR or CHAR type for text that compares and
	// sorts by bytes (COLLATE "C" on PostgreSQL; MySQL tables get a
	// binary collation as their default, SQLite compares bytes already).
	Binary string
	// ASCII follows a CHAR type for text of ASCII only (hex hashes): one
	// byte a character on MySQL, where utf8mb4 would reserve four.
	ASCII string
}

// Types returns the column types of the schema's dialect.
func (s Schema) Types() ColumnTypes {
	types := ColumnTypes{BigInt: "BIGINT"}
	switch s.db.dialect {
	case enums.DialectMySQL:
		types.ID = "id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY"
		types.ASCII = " CHARACTER SET ascii COLLATE ascii_bin"
	case enums.DialectPostgreSQL:
		types.ID = "id BIGSERIAL PRIMARY KEY"
		types.Binary = ` COLLATE "C"`
	default:
		types.BigInt = "INTEGER"
		types.ID = "id INTEGER PRIMARY KEY AUTOINCREMENT"
	}
	return types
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

// Drop drops the tables, in the reverse order of Tables (of the tables
// given to NewSchemaOf).
func (s Schema) Drop(ctx context.Context) error {
	tables := s.tables()
	slices.Reverse(tables)
	for _, t := range tables {
		if _, err := s.db.Exec(ctx, "DROP TABLE IF EXISTS "+s.db.table(t.Name)); err != nil {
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

func (s Schema) tables() []TableDef {
	if s.of {
		return slices.Clone(s.own)
	}
	types := s.Types()
	bigint, id := types.BigInt, types.ID
	key := func(length int) string { return fmt.Sprintf("VARCHAR(%d)%s", length, types.Binary) }
	return []TableDef{
		{"rules", []string{
			"ip " + key(45) + " NOT NULL PRIMARY KEY",
			"type VARCHAR(16) NOT NULL",
			"reason VARCHAR(32) NOT NULL",
			"created_at " + bigint + " NOT NULL",
			"expires_at " + bigint + " NULL",
			"attempts INTEGER NOT NULL DEFAULT 0",
			"last_attempt_at " + bigint + " NULL",
		}, []IndexDef{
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
		}, []IndexDef{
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
		}, []IndexDef{
			{"_expires_at_index", []string{"expires_at"}, false},
		}},
		{"pool_members", []string{
			id,
			"pool " + key(191) + " NOT NULL",
			"member CHAR(64)" + types.ASCII + " NOT NULL",
			"seen_at " + bigint + " NOT NULL",
			"expires_at " + bigint + " NOT NULL",
		}, []IndexDef{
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
		}, []IndexDef{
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
		for _, ix := range t.Indexes {
			name := s.db.prefix + t.Name + ix.Suffix
			exists, err := s.db.Int(ctx,
				"SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?",
				s.db.prefix+t.Name, name)
			if err != nil {
				return err
			}
			if exists > 0 {
				continue
			}
			if _, err := s.db.Exec(ctx, fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)",
				uniqueWord(ix.Unique), s.db.dialect.Quote(name), s.db.table(t.Name), strings.Join(ix.Columns, ", "))); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s Schema) createTable(t TableDef) []string {
	name := s.db.table(t.Name)
	// MySQL has no CREATE INDEX IF NOT EXISTS, so its indexes go inline.
	if s.db.dialect == enums.DialectMySQL {
		columns := slices.Clone(t.Columns)
		for _, ix := range t.Indexes {
			keyword := "KEY"
			if ix.Unique {
				keyword = "UNIQUE KEY"
			}
			columns = append(columns, fmt.Sprintf("%s %s (%s)", keyword, s.db.dialect.Quote(s.db.prefix+t.Name+ix.Suffix), strings.Join(ix.Columns, ", ")))
		}
		return []string{fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n    %s\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
			name, strings.Join(columns, ",\n    "))}
	}
	statements := []string{fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n    %s\n)", name, strings.Join(t.Columns, ",\n    "))}
	for _, ix := range t.Indexes {
		statements = append(statements, fmt.Sprintf("CREATE %sINDEX IF NOT EXISTS %s ON %s (%s)",
			uniqueWord(ix.Unique), s.db.dialect.Quote(s.db.prefix+t.Name+ix.Suffix), name, strings.Join(ix.Columns, ", ")))
	}
	return statements
}

func uniqueWord(unique bool) string {
	if unique {
		return "UNIQUE "
	}
	return ""
}
