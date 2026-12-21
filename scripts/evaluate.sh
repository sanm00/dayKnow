#!/bin/sh
# Offline only. All libraries and input files are temporary.
set -eu
cd "$(dirname "$0")/.."
case "${1:-all}" in
  quality) DK_QUALITY=1 go test -count=1 -v ./internal/store -run '^TestRetrievalQuality$' ;;
  scale) DK_SCALE=1 go test -timeout=30m -count=1 -v ./internal/store -run '^TestScale$' ;;
  all) scripts/evaluate.sh quality && scripts/evaluate.sh scale ;;
  *) echo "usage: scripts/evaluate.sh [quality|scale|all]" >&2; exit 2 ;;
esac
