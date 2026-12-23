#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' dayknow.go)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
mkdir -p dist
source_url="https://github.com/sanm00/dayKnow/blob/$(git rev-parse HEAD)"
# Keep local reports, configuration, editor files and links out of archives.
git ls-files -z -- LICENSE README.md README.en.md 'CHANGELOG*.md' 'ROADMAP*.md' 'CONTRIBUTING*.md' 'SECURITY*.md' 'CODE_OF_CONDUCT*.md' docs skills examples > "$stage/manifest"
while IFS= read -r -d '' path; do
  [[ -f "$path" && ! -L "$path" ]]
  mkdir -p "$stage/$(dirname "$path")"
  if [[ "$path" == *.md ]]; then
    # Keep links to files outside the archive pinned to the build commit.
    sed -E "s@\\]\\((\\.\\./)*(internal|scripts|reports)/@]($source_url/\\2/@g" "$path" > "$stage/$path"
  else
    cp "$path" "$stage/$path"
  fi
done < "$stage/manifest"
files=()
for os in linux darwin; do
  for arch in amd64 arm64; do
    file="dayknow_${version}_${os}_${arch}.tar.gz"
    echo "$file"
    GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$stage/dk" ./cmd/dk
    (cd "$stage" && tar -czf "$file" dk LICENSE README*.md CHANGELOG*.md ROADMAP*.md CONTRIBUTING*.md SECURITY*.md CODE_OF_CONDUCT*.md docs skills examples)
    mv "$stage/$file" "dist/$file"
    files+=("$file")
  done
done
cd dist
shasum -a 256 "${files[@]}" > SHA256SUMS
shasum -a 256 -c SHA256SUMS
