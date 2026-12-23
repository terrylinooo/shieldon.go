#!/usr/bin/env bash
# What changed in the PHP repository's panel since the commit this port
# copied (contracts/panel/UPSTREAM), as contracts/panel/README.md
# "Updating from the PHP repository" describes it:
#
#   scripts/panel-diff.sh <php-repo> [<php-ref>]      # ref: HEAD by default
#   scripts/panel-diff.sh <php-repo> <php-ref> --stat # the files only
#
# It shows the log and the diff of resources/panel, contracts/panel, the
# screenshot harness, the bundled edge range lists and the REST API
# document (docs/3.x/openapi.json, the frontend test's fixture) between
# UPSTREAM and the ref (git -C <php-repo> diff), then lists the files of
# this port's copies that differ from UPSTREAM's, are missing, or were
# added: the differences PANEL.md documents, and nothing else.
set -euo pipefail

if [[ $# -lt 1 || $# -gt 3 ]]; then
  echo "usage: $0 <php-repo> [<php-ref>] [--stat]" >&2
  exit 2
fi
php="$1"
ref="${2:-HEAD}"
stat="${3:-}"
port="$(cd "$(dirname "$0")/.." && pwd)"
upstream="$(tr -d '[:space:]' <"$port/contracts/panel/UPSTREAM")"
paths=(contracts/panel resources/panel scripts/panel-screenshots.mjs src/Core/Http/EdgeRanges docs/3.x/openapi.json)

echo "==> PHP commits since $upstream (${ref})"
git -C "$php" log --oneline "$upstream..$ref" -- "${paths[@]}"

echo
echo "==> what changed"
if [[ "$stat" == "--stat" ]]; then
  git -C "$php" diff --stat "$upstream" "$ref" -- "${paths[@]}"
else
  git -C "$php" diff "$upstream" "$ref" -- "${paths[@]}"
fi

echo
echo "==> this port's copies against $upstream"
# resources/panel is copied to panel/frontend; the other two keep their paths.
for path in contracts/panel resources/panel scripts/panel-screenshots.mjs; do
  git -C "$php" ls-tree -r --name-only "$upstream" -- "$path" | while read -r file; do
    copy="$file"
    [[ "$file" == resources/panel/* ]] && copy="panel/frontend/${file#resources/panel/}"
    if [[ ! -e "$port/$copy" ]]; then
      echo "missing: $copy"
    elif ! git -C "$php" show "$upstream:$file" | cmp -s - "$port/$copy"; then
      echo "differs: $copy"
    fi
  done
done

# The REST API document, copied as the frontend test's fixture.
fixture=panel/frontend/test/fixtures/rest-openapi.json
if ! git -C "$php" show "$upstream:docs/3.x/openapi.json" | cmp -s - "$port/$fixture"; then
  echo "differs: $fixture (from docs/3.x/openapi.json)"
fi

# Files of the copies that UPSTREAM does not have (git's view, so
# node_modules/ and coverage/ do not count). PANEL.md documents these.
added=(contracts/panel/UPSTREAM panel/frontend/UPSTREAM panel/frontend/go.mod "$fixture" panel/frontend/src/i18n/port.ts panel/frontend/test/port-words.test.ts)
git -C "$port" ls-files --cached --others --exclude-standard -- contracts/panel panel/frontend scripts/panel-screenshots.mjs |
  while read -r copy; do
    file="$copy"
    [[ "$copy" == panel/frontend/* ]] && file="resources/panel/${copy#panel/frontend/}"
    if [[ -z "$(git -C "$php" ls-tree --name-only "$upstream" -- "$file")" ]]; then
      if [[ " ${added[*]} " == *" $copy "* ]]; then
        echo "added: $copy"
      else
        echo "added, not in PANEL.md: $copy"
      fi
    fi
  done
