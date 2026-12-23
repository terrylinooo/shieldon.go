#!/usr/bin/env bash
# Runs the SQL stores' tests of the admin panel (panel.SQLAccountStore,
# panel.SQLSessionStore, panel.SQLTwoFactorPolicy, and the contract's
# cases over them) and of the configuration (setup.Build and Migrate over
# the app's connection) on real MySQL and PostgreSQL databases.
#
# The module takes no dependencies, so its own test binary has no SQL
# driver: this script copies the module to a temporary directory, adds
# github.com/go-sql-driver/mysql and github.com/jackc/pgx/v5 to the copy's
# go.mod, links them into the tests of panel and setup and runs them there. The
# checkout itself is not changed. Name the databases (either or both):
#
#   SHIELDON_TEST_MYSQL_DSN='shieldon:shieldon@tcp(127.0.0.1:3306)/shieldon' \
#   SHIELDON_TEST_PGSQL_DSN='postgres://shieldon:shieldon@127.0.0.1:5432/shieldon' \
#     scripts/sql-databases.sh
#
# The PHP repository's docker compose has both (docker compose up -d --wait
# mysql postgres). Every test makes tables of a random prefix of its own
# and drops them. Extra arguments go to go test (-v, -run ...).
set -euo pipefail

MYSQL_DRIVER="github.com/go-sql-driver/mysql@v1.11.0"
PGSQL_DRIVER="github.com/jackc/pgx/v5@v5.13.0"

cd "$(dirname "$0")/.."

if [[ -z "${SHIELDON_TEST_MYSQL_DSN:-}" && -z "${SHIELDON_TEST_PGSQL_DSN:-}" ]]; then
  echo "sql-databases: set SHIELDON_TEST_MYSQL_DSN and/or SHIELDON_TEST_PGSQL_DSN" >&2
  exit 2
fi

if command -v go >/dev/null 2>&1; then
  GO=(go)
elif command -v mise >/dev/null 2>&1; then
  GO=(mise exec -- go)
else
  echo "sql-databases: no Go toolchain found (install Go or mise)" >&2
  exit 1
fi

copy="$(mktemp -d "${TMPDIR:-/tmp}/shieldon-sql.XXXXXX")"
trap 'rm -rf "$copy"' EXIT

# The tracked files and the new ones, without the frontend's node_modules,
# and without the tracked files deleted from the working tree (not
# committed yet), which tar could not read.
git ls-files -z --cached --others --exclude-standard --deduplicate |
  while IFS= read -r -d '' f; do
    if [[ -e $f ]]; then printf '%s\0' "$f"; fi
  done |
  tar --null -T - -cf - | tar -xf - -C "$copy"

for pkg in panel setup; do
  cat >"$copy/$pkg/zz_sql_drivers_test.go" <<EOF
package $pkg

import (
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)
EOF
done

cd "$copy"
GOFLAGS=-mod=mod "${GO[@]}" get "$MYSQL_DRIVER" "$PGSQL_DRIVER" >/dev/null
GOFLAGS=-mod=mod "${GO[@]}" mod tidy >/dev/null
"${GO[@]}" test -count=1 -race -run 'SQL|RealDatabases|UniqueIndex' "$@" ./panel ./setup
