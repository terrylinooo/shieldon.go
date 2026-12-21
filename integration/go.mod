// Dev-only: the SQL store tests against real MySQL and PostgreSQL servers.
// A module of its own, so that the drivers they need never reach the
// library's go.mod, which requires nothing.
module github.com/terrylinooo/shieldon.go/integration

go 1.25.0

replace github.com/terrylinooo/shieldon.go => ../

require (
	github.com/go-sql-driver/mysql v1.11.0
	github.com/lib/pq v1.12.3
	github.com/terrylinooo/shieldon.go v0.0.0-00010101000000-000000000000
)

require filippo.io/edwards25519 v1.2.0 // indirect
