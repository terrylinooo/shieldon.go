#!/usr/bin/env bash
# The single gate of shieldon.go. Runs every check and exits non-zero on the
# first failure:
#
#   1. format        gofmt -l prints nothing
#   2. type check    go vet ./... (compiles every package and its tests)
#   3. lint          staticcheck, pinned below (dev-only; not in go.mod)
#   4. architecture  the TestArch* tests of architecture_test.go (stdlib-only
#                    imports, dependency direction, contracts are interfaces,
#                    no debugging leftovers, the coverage gate itself, ...)
#   5. tests         go test -race over the whole module with coverage
#   6. coverage      total statement coverage must be 100.0%
#
# Run from anywhere: scripts/check.sh (KEEP_COVERAGE=1 scripts/check.sh keeps
# the coverage profile in coverage.out). Uses mise for the Go toolchain when
# plain go is not on PATH.
set -euo pipefail

STATICCHECK_VERSION="v0.8.2"

cd "$(dirname "$0")/.."

if command -v go >/dev/null 2>&1; then
  GO=(go)
elif command -v mise >/dev/null 2>&1; then
  GO=(mise exec -- go)
else
  echo "check: no Go toolchain found (install Go or mise)" >&2
  exit 1
fi

step() { printf '\n==> %s\n' "$1"; }

step "format (gofmt -l)"
# node_modules (the panel's frontend, the docs site) is npm's, not ours:
# some packages ship .go files.
unformatted="$(find . -name node_modules -prune -o -name '*.go' -print0 | xargs -0 "$("${GO[@]}" env GOROOT)/bin/gofmt" -l)"
if [[ -n "$unformatted" ]]; then
  echo "these files need gofmt:" >&2
  echo "$unformatted" >&2
  exit 1
fi
echo "ok"

step "type check (go vet)"
"${GO[@]}" vet ./...
echo "ok"

step "lint (staticcheck ${STATICCHECK_VERSION})"
# staticcheck itself needs a newer Go than the module's minimum (1.24);
# GOTOOLCHAIN=auto lets an older go command fetch the toolchain it asks for.
GOTOOLCHAIN=auto "${GO[@]}" run "honnef.co/go/tools/cmd/staticcheck@${STATICCHECK_VERSION}" ./...
echo "ok"

step "architecture (TestArch* in architecture_test.go)"
"${GO[@]}" test -count=1 -run '^TestArch' .

# The profile goes to a file of this run's own, so two runs at once (an
# editor, a second checkout) cannot overwrite each other's. KEEP_COVERAGE=1
# copies it to coverage.out for go tool cover.
profile="$(mktemp "${TMPDIR:-/tmp}/shieldon-coverage.XXXXXX")"
trap 'rm -f "$profile"' EXIT

step "tests (go test -race with coverage)"
"${GO[@]}" test -count=1 -race -covermode=atomic -coverpkg=./... -coverprofile="$profile" ./...

step "coverage (must be 100.0%)"
"${GO[@]}" run scripts/coverage.go "$profile"
if [[ "${KEEP_COVERAGE:-}" == "1" ]]; then
  cp "$profile" coverage.out
  echo "profile kept in coverage.out"
fi

printf '\nall gates passed\n'
