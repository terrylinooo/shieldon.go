#!/usr/bin/env bash
# The contract's screenshots of this port's panel (contracts/panel/README.md,
# "A port's screenshots"), for the pages this port serves so far, compared
# with the committed baselines:
#
#   scripts/panel-screenshots.sh                 # every page served (SERVED below)
#   scripts/panel-screenshots.sh Login,Account,Users
#   FUZZY=1 scripts/panel-screenshots.sh         # another Chromium than browser.json's
#   PORT=8765 OUT=shots scripts/panel-screenshots.sh
#
# It starts the panel on the seed (TestFixtureServer in panel/, a test
# that serves until it is stopped: the seed loaded, the clock frozen at the
# seed's now, on 127.0.0.1), runs scripts/panel-screenshots.mjs against it
# with --base-url, then compares. The screenshots and the diff images of
# those that differ are in $OUT (default shots/port, ignored by git).
#
# Needs Node 22 or later and a Chromium (chromium, chromium-browser or
# google-chrome on the PATH, or $CHROMIUM); development only.
set -euo pipefail

cd "$(dirname "$0")/.."

# The pages this port serves, by pages.json's names (a page's phone shot,
# Login--mobile, comes with it). panel/screenshots_test.go checks that they
# are the screen cases the replay test takes in.
SERVED="Login,Account,Dashboard,Rules,Logs,Audit,Users,Settings,System,Edge,EdgeBlocklist,EdgeRanges,Components"
PAGES="${1:-$SERVED}"
PORT="${PORT:-8765}"
OUT="${OUT:-shots/port}"

if command -v go >/dev/null 2>&1; then
  GO=(go)
else
  GO=(mise exec -- go)
fi

compare=()
if [[ "${FUZZY:-}" == "1" ]]; then
  compare+=(--fuzzy)
fi

work="$(mktemp -d "${TMPDIR:-/tmp}/shieldon-fixture.XXXXXX")"
log="$work/server.log"
# The test binary, run directly (from panel/, as go test runs it), so that
# stopping it stops the server: go test would leave its child running.
"${GO[@]}" test -c -o "$work/panel.test" ./panel
(cd panel && exec env SHIELDON_PANEL_FIXTURE="127.0.0.1:${PORT}" "$work/panel.test" -test.run '^TestFixtureServer$' -test.count=1 -test.timeout=0 -test.v) >"$log" 2>&1 &
server=$!
cleanup() {
  kill "$server" 2>/dev/null || true
  wait "$server" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

# Wait for the server to listen.
for _ in $(seq 1 120); do
  if grep -q "the panel on the seed" "$log"; then
    break
  fi
  if ! kill -0 "$server" 2>/dev/null; then
    cat "$log" >&2
    exit 1
  fi
  sleep 0.5
done
grep -q "the panel on the seed" "$log" || { cat "$log" >&2; exit 1; }

rm -rf "$OUT"
node scripts/panel-screenshots.mjs --base-url "http://127.0.0.1:${PORT}" --out "$OUT" --pages "$PAGES" --no-compare
node scripts/panel-screenshots.mjs --compare "$OUT" --pages "$PAGES" "${compare[@]}"
