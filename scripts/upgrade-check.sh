#!/usr/bin/env bash
# Exercise the Homebrew-pinned source revision without touching user data.
set -euo pipefail
cd "$(dirname "$0")/.."
dk=${1:-bin/dk}
revision=$(sed -n 's/.*revision: "\([0-9a-f]*\)".*/\1/p' Formula/dayknow.rb)
[[ "$revision" =~ ^[0-9a-f]{40}$ ]]
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export DAYKNOW_HOME="$tmp/library"
mkdir "$tmp/old"
git archive "$revision" | tar -xf - -C "$tmp/old"
(cd "$tmp/old" && CGO_ENABLED=0 go build -buildvcs=false -trimpath -o "$tmp/previous" ./cmd/dk)
"$tmp/previous" --version
"$tmp/previous" init
printf '# Upgrade\nSynthetic note\n' | "$tmp/previous" add - --scope global --json > "$tmp/draft.json"
cp "$DAYKNOW_HOME/config.yaml" "$tmp/original"
"$dk" init
cmp "$DAYKNOW_HOME/config.yaml" "$tmp/original"
[[ "$("$dk" config review.mode)" == smart ]]
"$dk" doctor
"$dk" backup "$tmp/backup"
"$dk" restore "$tmp/backup" "$tmp/restored"
for home in "$DAYKNOW_HOME" "$tmp/restored"; do
  "$dk" review --default --home "$home" --json > "$tmp/check.json"
  python3 - "$tmp" <<'PY'
import json, sys
from pathlib import Path
path=Path(sys.argv[1])
draft=json.loads((path/"draft.json").read_text())["data"]
rows=json.loads((path/"check.json").read_text())["data"]
assert len(rows)==1 and rows[0]["id"]==draft["id"]
PY
  "$dk" doctor --home "$home"
done
