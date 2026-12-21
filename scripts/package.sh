#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' dayknow.go)
test -n "$version"
stage=$(mktemp -d)
mkdir -p dist
files=()
for os in linux darwin; do
  for arch in amd64 arm64; do
    file="dayknow_${version}_${os}_${arch}.tar.gz"
    echo "$file"
    GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$stage/dk" ./cmd/dk
    tar -czf "dist/$file" LICENSE README.md README.en.md CHANGELOG*.md ROADMAP*.md CONTRIBUTING*.md SECURITY*.md CODE_OF_CONDUCT*.md docs skills examples -C "$stage" dk
    files+=("$file")
  done
done
cd dist
shasum -a 256 "${files[@]}" > SHA256SUMS
shasum -a 256 -c SHA256SUMS
