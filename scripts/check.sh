#!/usr/bin/env bash
# Fast gate for agents (run by the Claude Code Stop hook) and humans.
# Runs only the `make check-*` targets whose area has uncommitted changes,
# so a typical run stays under two minutes. `--all` runs the full `make check`,
# which is still what AGENTS.md requires before every commit.
# Exit 0 = all selected checks passed, 1 = at least one failed (list at the end).
set -uo pipefail
cd "$(dirname "$0")/.."

if [ "${1:-}" = "--all" ]; then
  exec make check
fi

changed=$(git status --porcelain --untracked-files=all | cut -c4-)
targets=()
echo "$changed" | grep -qE '^(cmd|internal)/|^go\.(mod|sum)$' && targets+=(check-go)
echo "$changed" | grep -qE '^web/' && targets+=(check-web)
echo "$changed" | grep -qE '^deploy/' && targets+=(check-deploy)
echo "$changed" | grep -qE '^desktop/' && targets+=(check-desktop)

if [ ${#targets[@]} -eq 0 ]; then
  echo "check.sh: no Go, web, deploy or desktop changes, nothing to check"
  exit 0
fi

failed=()
for t in "${targets[@]}"; do
  echo "== make $t"
  make "$t" || failed+=("$t")
done

if [ ${#failed[@]} -gt 0 ]; then
  echo
  echo "check.sh FAILED: ${failed[*]}"
  exit 1
fi
echo "check.sh passed: ${targets[*]}"
