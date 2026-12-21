#!/bin/sh
# From the repository root. Pass --live explicitly to contact a provider.
set -eu
if [ ! -f scripts/benchmark/main.go ]; then
  echo 'Run from the DayKnow repository root.' >&2
  exit 2
fi
exec go run ./scripts/benchmark "$@"
