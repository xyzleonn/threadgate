#!/usr/bin/env bash
# Serves the built panel from the Go binary (same CSP as production) with a
# throwaway database and a mocked WireGuard. Used by the end-to-end tests.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$(mktemp -d)
(cd web && npm run build >/dev/null)
go build -o "$dir/schleuse" ./cmd/schleuse
printf '%s\n' "$E2E_PASSWORD" | "$dir/schleuse" admin init -db "$dir/e2e.db" -password-stdin >/dev/null
exec "$dir/schleuse" serve -mock -db "$dir/e2e.db" -listen "127.0.0.1:$E2E_PORT" \
  -endpoint 203.0.113.10:51820
