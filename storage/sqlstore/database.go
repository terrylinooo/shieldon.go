// Package sqlstore holds the stores in a SQL database (PHP Storage\Pdo):
// counters, rules, logs, settings and edge state, through database/sql.
//
// The module ships no driver (it takes no dependencies): open a *sql.DB
// with the driver of your choice (for example modernc.org/sqlite or
// github.com/mattn/go-sqlite3 for SQLite, github.com/go-sql-driver/mysql,
// github.com/jackc/pgx/v5/stdlib or github.com/lib/pq) and name its
// dialect. The SQL, the placeholders and the schema are the PHP ones, so
// a database can be shared with the PHP version (PostgreSQL statements are
// written with ? as PHP's PDO takes them and sent with $1, $2, ...).
//
// An in-memory SQLite database belongs to one connection: give such a
// *sql.DB SetMaxOpenConns(1), or use a file.
package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
)

// DefaultPrefix is the table prefix PHP uses by default.
const DefaultPrefix = "shieldon_"

// Tables returns the tables of the SQL stores, created by Schema, in the
// order Schema creates them.
func Tables() []string {
	return []string{"rules", "logs", "settings", "counters", "pool_members", "edge_syncs", "edge_entries"}
}

var prefixPattern = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]{0,31})?$`)

// executor runs statements: a *sql.DB, a *sql.Tx or a *sql.Conn.
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Database is a database/sql handle with the dialect and the table prefix
// the SQL stores share (PHP Pdo\Database).
//
// Table names are a fixed set joined to a validated prefix, and every
// value goes through a bound parameter, so nothing from a request ever
// becomes SQL. The SQL is meant to run on MySQL 5.7+, MariaDB 10.3+,
// PostgreSQL 10+ and SQLite 3.24+ (the first versions with the upserts it
// uses); the port's own tests run it on SQLite.
type Database struct {
	db      *sql.DB
	exec    executor
	inTx    bool
	dialect enums.Dialect
	prefix  string
}

// NewDatabase returns a Database over db for dialect, with tables named
// prefix + name (use DefaultPrefix for PHP's default). It returns an error
// wrapping storage.ErrInvalidArgument when the prefix is not empty or up
// to 32 letters, digits and underscores not starting with a digit, or the
// dialect is not one of enums.Dialects.
func NewDatabase(db *sql.DB, dialect enums.Dialect, prefix string) (*Database, error) {
	if !prefixPattern.MatchString(prefix) {
		return nil, storeerr.Invalid(
			`The table prefix must be empty or up to 32 letters, digits and underscores not starting with a digit, "%s" given.`, prefix)
	}
	if _, ok := enums.ParseDialect(string(dialect)); !ok {
		return nil, storeerr.Invalid(`The "%s" SQL dialect is not supported; use mysql, pgsql or sqlite.`, dialect)
	}
	return &Database{db: db, exec: db, dialect: dialect, prefix: prefix}, nil
}

// DB returns the handle.
func (d *Database) DB() *sql.DB { return d.db }

// Dialect returns the SQL dialect.
func (d *Database) Dialect() enums.Dialect { return d.dialect }

// Prefix returns the table prefix.
func (d *Database) Prefix() string { return d.prefix }

// InTransaction reports whether statements run in a transaction (WithTx,
// or inside Atomically).
func (d *Database) InTransaction() bool { return d.inTx }

// WithTx returns a Database whose statements run in tx, a transaction the
// caller opened on the same handle and commits or rolls back itself:
// Atomically joins it instead of opening its own. Stores built on the
// returned Database write in tx.
func (d *Database) WithTx(tx *sql.Tx) *Database {
	c := *d
	c.exec, c.inTx = tx, true
	return &c
}

// Table returns the quoted, prefixed name of one of Tables. It returns an
// error wrapping storage.ErrInvalidArgument for any other name.
func (d *Database) Table(name string) (string, error) {
	n, err := d.Name(name, "")
	if err != nil {
		return "", err
	}
	return d.dialect.Quote(n), nil
}

// Name returns the prefixed name of one of Tables, or of an index on one
// (with suffix), unquoted. It returns an error wrapping
// storage.ErrInvalidArgument when table is not one of Tables.
func (d *Database) Name(table, suffix string) (string, error) {
	if !slices.Contains(Tables(), table) {
		return "", storeerr.Invalid(`"%s" is not a Shieldon table.`, table)
	}
	return d.prefix + table + suffix, nil
}

// table is Table for the package's own, fixed names.
func (d *Database) table(name string) string { return d.dialect.Quote(d.prefix + name) }

// Exec runs a statement with its arguments bound (int64 for integers,
// string, nil for NULL). On PostgreSQL the ? placeholders become $1, $2,
// and so on.
func (d *Database) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.exec.ExecContext(ctx, d.placeholders(query), args...)
}

// Query runs a query with its arguments bound, as Exec.
func (d *Database) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.exec.QueryContext(ctx, d.placeholders(query), args...)
}

// affected runs a statement and returns the number of rows it changed.
func (d *Database) affected(ctx context.Context, query string, args ...any) (int, error) {
	res, err := d.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Int returns the first column of the first row as an integer, 0 when
// there is no row or it is NULL (PHP (int) Database::value()).
func (d *Database) Int(ctx context.Context, query string, args ...any) (int64, error) {
	rows, err := d.Query(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	values, err := collect(rows, func(rows *sql.Rows) (sql.NullInt64, error) {
		var v sql.NullInt64
		return v, rows.Scan(&v)
	})
	if err != nil || len(values) == 0 {
		return 0, err
	}
	return values[0].Int64, nil
}

// Atomically runs fn in a transaction, committed when fn returns nil and
// rolled back otherwise (also when fn panics), or in the caller's
// transaction when there is one (WithTx). fn gets the Database to run its
// statements on.
func (d *Database) Atomically(ctx context.Context, fn func(tx *Database) error) error {
	if d.inTx {
		return fn(d)
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rolls back when fn fails or panics; after a commit it does nothing.
	defer func() { _ = tx.Rollback() }()
	if err := fn(d.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// pinned runs fn on one connection: the transaction's when there is one,
// otherwise a connection taken from the pool for the call, so statements
// that rely on connection state (MySQL's LAST_INSERT_ID()) see each other.
func (d *Database) pinned(ctx context.Context, fn func(on *Database) error) error {
	if d.inTx {
		return fn(d)
	}
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	c := *d
	c.exec = conn
	return fn(&c)
}

// placeholders turns ? into $1, $2, ... for PostgreSQL, outside quoted
// text.
func (d *Database) placeholders(query string) string {
	if d.dialect != enums.DialectPostgreSQL || !strings.Contains(query, "?") {
		return query
	}
	var b strings.Builder
	n := 0
	var quote byte
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '?':
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// collect reads every row with scan and closes rows.
func collect[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// marks returns n comma-separated placeholders.
func marks(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// corrupt reports a stored row the store cannot read.
type corruptError struct{ what string }

func (e *corruptError) Error() string { return "sqlstore: corrupt row: " + e.what }
func (e *corruptError) Unwrap() error { return ErrCorruptRow }

// ErrCorruptRow is wrapped by the error a store returns for a stored row
// that holds a value no store writes (an unknown rule type, say), where
// PHP's enum or value constructors throw.
var ErrCorruptRow = errors.New("sqlstore: corrupt row")

func corrupt(format string, args ...any) error {
	return &corruptError{what: fmt.Sprintf(format, args...)}
}
