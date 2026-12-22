#!/usr/bin/env bash
# Install only the reusable skill, never project instructions or MCP permissions.
set -euo pipefail
if [[ $# != 2 || ! -d "$2" ]]; then
  echo 'usage: skills/install.sh codex|claude PROJECT_DIR' >&2
  exit 2
fi
case "$1" in
  codex) root=.agents ;;
  claude) root=.claude ;;
  *) echo 'expected codex or claude' >&2; exit 2 ;;
esac
src="$(cd "$(dirname "$0")" && pwd)/dayknow"
target="$(cd "$2" && pwd)/$root/skills"
[[ ! -L "$target" && ! -L "$(dirname "$target")" ]] || exit 2
mkdir -p "$target"
mkdir "$target/dayknow"
cp "$src/SKILL.md" "$src/SKILL.zh.md" "$target/dayknow/"
printf '%s\n' "$target/dayknow"
