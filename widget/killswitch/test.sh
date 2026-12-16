#!/usr/bin/env bash
# Checks the rules without root: syntax, order and that bad input is refused.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { echo "killswitch: $1" >&2; exit 1; }
rules() { SCHLEUSE_KS_CONF=$tmp/conf sh ./schleuse-killswitch rules; }

printf 'SERVER=203.0.113.10\nPORT=51820\nTUNNEL4=10.66.0.2\nTUNNEL6=fdd2:8840:f04b::2\n' >"$tmp/conf"
rules >"$tmp/rules"
pfctl -n -f "$tmp/rules" 2>/dev/null || fail "pf lehnt die Regeln ab"
[ "$(tail -1 "$tmp/rules")" = "block drop out quick all" ] || fail "Sperre muss zuletzt stehen"
[ "$(grep -n 'port { 53' "$tmp/rules" | cut -d: -f1)" -lt "$(grep -n '192.168' "$tmp/rules" | cut -d: -f1)" ] ||
  fail "DNS ins Heimnetz wäre offen"

printf 'SERVER=any port 1\nPORT=51820\nTUNNEL4=10.66.0.2\nTUNNEL6=fdd2::2\n' >"$tmp/conf"
rules >/dev/null 2>&1 && fail "kaputte Konfiguration angenommen"
echo "killswitch: ok"
