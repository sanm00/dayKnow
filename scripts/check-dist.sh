#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' dayknow.go)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
cd dist
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
printf '%s\n' dayknow_"${version}"_{linux,darwin}_{amd64,arm64}.tar.gz | sort > "$tmp/expected"
awk '{print $2}' SHA256SUMS | sort | diff -u "$tmp/expected" -
shasum -a 256 -c SHA256SUMS
native="$(go env GOOS)_$(go env GOARCH)"
while read -r archive; do
  tar -tzf "$archive" > "$tmp/list"
  for item in dk LICENSE README.md README.en.md skills/dayknow/SKILL.md docs/cli.md docs/cli.en.md; do
    grep -Fxq "$item" "$tmp/list"
  done
  if [[ "$archive" == *"_$native.tar.gz" ]]; then
    tar -xzf "$archive" -C "$tmp" dk
  fi
done < "$tmp/expected"
export DAYKNOW_HOME="$tmp/home"
"$tmp/dk" --version | grep -Fx "dk version $version"
"$tmp/dk" init
"$tmp/dk" doctor
"$tmp/dk" status --json
python3 ../scripts/smoke.py "$tmp/dk"
if [[ $# == 1 ]]; then
  install -m 755 "$tmp/dk" "$1"
fi
