package enums

// DatabaseDriver is where a configuration keeps every table (package
// setup, the "database.driver" key, as the PHP package's
// config/shieldon.php "database.connection"): the firewall's rules, logs,
// settings and edge state, and the admin panel's accounts, two-factor
// policy and, by default, sessions and counters.
type DatabaseDriver string

const (
	// DatabaseDriverMemory keeps everything in the process: tests and
	// demos only, a restart forgets it all.
	DatabaseDriverMemory DatabaseDriver = "memory"
	// DatabaseDriverSQLite, DatabaseDriverMySQL and
	// DatabaseDriverPostgreSQL are a SQL database over the app's own
	// *sql.DB (the module ships no driver).
	DatabaseDriverSQLite     DatabaseDriver = "sqlite"
	DatabaseDriverMySQL      DatabaseDriver = "mysql"
	DatabaseDriverPostgreSQL DatabaseDriver = "pgsql"
	// DatabaseDriverFile is a directory, needing no driver (Go only): the
	// panel's accounts and two-factor policy in JSON files, the counters
	// and the sessions in a file cache.
	DatabaseDriverFile DatabaseDriver = "file"
)

// DatabaseDrivers returns every DatabaseDriver in declaration order.
func DatabaseDrivers() []DatabaseDriver {
	return []DatabaseDriver{DatabaseDriverMemory, DatabaseDriverSQLite, DatabaseDriverMySQL, DatabaseDriverPostgreSQL, DatabaseDriverFile}
}

// ParseDatabaseDriver returns the DatabaseDriver whose value is s.
func ParseDatabaseDriver(s string) (DatabaseDriver, bool) { return parse(s, DatabaseDrivers()) }

// Dialect returns the SQL dialect of a SQL driver, and false for memory
// and file.
func (d DatabaseDriver) Dialect() (Dialect, bool) { return ParseDialect(string(d)) }
