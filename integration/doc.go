// Package integration runs the SQL stores of shieldon.go
// (storage/sqlstore) against real MySQL and PostgreSQL servers, which the
// library's own tests cannot reach: it imports no driver, so they run the
// SQLite dialect and, over SQLite, the PostgreSQL statements, and check the
// MySQL-only statements as text.
//
// The tests are skipped unless a server is named:
//
//	SHIELDON_TEST_MYSQL_DSN='root:secret@tcp(127.0.0.1:3306)/shieldon' \
//	SHIELDON_TEST_POSTGRES_DSN='postgres://postgres:secret@127.0.0.1:5432/shieldon?sslmode=disable' \
//	go test ./...
//
// With SHIELDON_TEST_ENGINES_REQUIRED set, as in CI, a missing DSN fails
// instead.
//
// Every case gets tables of its own (a random prefix), dropped after it,
// so the database may be shared. CI runs them against service containers
// (.github/workflows/ci.yml, job sql-engines).
package integration
