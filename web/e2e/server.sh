#!/usr/bin/env bash
# Serves the built panel from the Go binary (same CSP as production) with a
# throwaway database and a mocked WireGuard. Used by the end-to-end tests.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$(mktemp -d)
(cd web && npm run build >/dev/null)
go build -o "$dir/schleuse" ./cmd/schleuse
printf '%s\n' "$E2E_PASSWORD" | "$dir/schleuse" admin init -db "$dir/e2e.db" -password-stdin >/dev/null
# A blocker as the server's job would leave it; nothing applies changes here.
mkdir -p "$dir/blocker/lists"
printf 'state ok\ncount 1\nrev 0\n' >"$dir/blocker/status"
printf 'server:\n    local-zone: "ads.example." always_nxdomain\n' >"$dir/blocker/conf"
printf '||ads.example^\n' >"$dir/blocker/lists/ublock.0"
exec "$dir/schleuse" serve -mock -db "$dir/e2e.db" -listen "127.0.0.1:$E2E_PORT" \
  -endpoint 203.0.113.10:51820 -blocker-status "$dir/blocker/status" -blocker-conf "$dir/blocker/conf"
