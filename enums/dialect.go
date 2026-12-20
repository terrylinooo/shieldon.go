package enums

import (
	"fmt"
	"strings"
)

// Dialect is an SQL database the SQL stores support, and the syntax that
// differs between them. Telling the dialect of a database handle (PHP
// Dialect::of(PDO)) lives in storage/sqlstore.
type Dialect string

const (
	DialectMySQL      Dialect = "mysql"
	DialectPostgreSQL Dialect = "pgsql"
	DialectSQLite     Dialect = "sqlite"
)

// Dialects returns every Dialect in declaration order.
func Dialects() []Dialect { return []Dialect{DialectMySQL, DialectPostgreSQL, DialectSQLite} }

// ParseDialect returns the Dialect whose value is s.
func ParseDialect(s string) (Dialect, bool) { return parse(s, Dialects()) }

// Quote quotes an identifier. Callers pass only identifiers they validated,
// so this is about reserved words, not about escaping input.
func (d Dialect) Quote(identifier string) string {
	if d == DialectMySQL {
		return "`" + identifier + "`"
	}
	return `"` + identifier + `"`
}

// Upsert returns an upsert: insert columns, or on a conflict on keys set
// update to the values that were to be inserted.
func (d Dialect) Upsert(table string, columns, keys, update []string) string {
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		table, strings.Join(columns, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", "))
	sets := make([]string, len(update))
	if d == DialectMySQL {
		// VALUES(col) is deprecated since MySQL 8.0.20 but still works, and
		// MariaDB and MySQL 5.7 have no row alias (INSERT ... AS new).
		for i, column := range update {
			sets[i] = fmt.Sprintf("%[1]s = VALUES(%[1]s)", column)
		}
		return sql + " ON DUPLICATE KEY UPDATE " + strings.Join(sets, ", ")
	}
	for i, column := range update {
		sets[i] = fmt.Sprintf("%[1]s = excluded.%[1]s", column)
	}
	return sql + fmt.Sprintf(" ON CONFLICT (%s) DO UPDATE SET ", strings.Join(keys, ", ")) + strings.Join(sets, ", ")
}
