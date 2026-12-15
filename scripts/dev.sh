#!/usr/bin/env bash
# Starts the Go backend (WireGuard mocked) and the Vite dev server together.
# Ctrl+C stops both. Works with the old bash 3.2 that ships with macOS.
set -euo pipefail
cd "$(dirname "$0")/.."

[ -d web/node_modules ] || (cd web && npm ci)
mkdir -p .dev

# Build first, then run the binary directly: `go run` would leave its child
# process behind when killed.
go build -o .dev/schleuse ./cmd/schleuse

pids=()
cleanup() {
  trap - EXIT INT TERM
  for pid in "${pids[@]}"; do
    # Kill the whole process group, so npm's vite child goes too.
    kill -TERM -- "-$pid" 2>/dev/null || kill -TERM "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
}
trap cleanup EXIT
trap 'cleanup; exit 0' INT TERM

set -m # each background job gets its own process group
./.dev/schleuse serve -mock -db .dev/schleuse.db -listen 127.0.0.1:8787 &
pids+=($!)
(cd web && exec npm run dev -- --clearScreen false) &
pids+=($!)
set +m

echo
echo "  Panel:  http://127.0.0.1:5173   (API: http://127.0.0.1:8787/api/health)"
echo "  Beenden mit Strg+C"
echo

# Stop everything as soon as one of the two exits.
while kill -0 "${pids[0]}" 2>/dev/null && kill -0 "${pids[1]}" 2>/dev/null; do
  sleep 1
done
echo "Ein Prozess ist beendet, stoppe den Rest." >&2
exit 1
