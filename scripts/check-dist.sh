#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../dist"
shasum -a 256 -c SHA256SUMS
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
native="$(go env GOOS)_$(go env GOARCH)"
count=0
while read -r hash archive; do
  tar -tzf "$archive" > "$tmp/list"
  for item in dk LICENSE README.md README.en.md skills/dayknow/SKILL.md docs/cli.md docs/cli.en.md; do
    grep -Fxq "$item" "$tmp/list"
  done
  if [[ "$archive" == *"_$native.tar.gz" ]]; then
    tar -xzf "$archive" -C "$tmp" dk
  fi
  count=$((count+1))
done < SHA256SUMS
test "$count" = 4
export DAYKNOW_HOME="$tmp/home"
"$tmp/dk" --version
"$tmp/dk" init
"$tmp/dk" doctor
"$tmp/dk" status --json
