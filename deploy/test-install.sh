#!/usr/bin/env bash
# Exercises install.sh with stubbed system tools in a temp folder: preview,
# first install, update and rollback. Needs no root and no Linux.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/root/etc" "$tmp/release"
export ROOT=$tmp/root HEALTH_TRIES=1 HEALTH_WAIT=0 LOG=$tmp/log
export PATH="$tmp/bin:$PATH"
echo 'iifname "wg0" tcp dport 8787 accept' >"$ROOT/etc/nftables.conf"
for tool in systemctl useradd chown ip; do
  printf '#!/bin/sh\necho "%s $*" >>"$LOG"\n' "$tool" >"$tmp/bin/$tool"
done
printf '#!/bin/sh\nexit 1\n' >"$tmp/bin/id"
printf '#!/bin/sh\nshift 3\nexec "$@"\n' >"$tmp/bin/runuser"
chmod +x "$tmp/bin"/*
cp "$here"/install.sh "$here"/backup.sh "$here"/restore-test.sh "$here"/*.service "$here"/*.timer "$tmp/release/"

release() { # name, exit code of "health"
  cat >"$tmp/release/schleuse" <<BIN
#!/bin/sh
echo "$1 \$*" >>"\$LOG"
case \$1 in
health) exit $2 ;;
backup) : >"\$4" ;;
esac
BIN
}
fail() {
  echo "test-install: $1" >&2
  exit 1
}
installed() { grep -q "echo \"$1 " "$ROOT/usr/local/bin/schleuse"; }

release v1 0
"$tmp/release/install.sh" --dry-run >/dev/null
[ ! -e "$ROOT/usr" ] || fail "Vorschau hat Dateien angelegt"
"$tmp/release/install.sh" >/dev/null 2>&1 && fail "ohne Endpunkt installiert"
"$tmp/release/install.sh" --endpoint 'x;rm:1' >/dev/null 2>&1 && fail "Endpunkt nicht geprüft"

"$tmp/release/install.sh" --endpoint 203.0.113.10:51820 >/dev/null
installed v1 || fail "v1 fehlt"
grep -q '^SCHLEUSE_ENDPOINT=203.0.113.10:51820$' "$ROOT/etc/schleuse/schleuse.env" || fail "env"

mkdir -p "$ROOT/var/lib/schleuse" && : >"$ROOT/var/lib/schleuse/schleuse.db"
release v2 0
"$tmp/release/install.sh" >/dev/null
installed v2 || fail "v2 fehlt"

# A new endpoint must not drop other settings.
echo 'SCHLEUSE_EMERGENCY_NAME=MacBook Air' >>"$ROOT/etc/schleuse/schleuse.env"
"$tmp/release/install.sh" --endpoint 203.0.113.11:51820 >/dev/null
grep -q '^SCHLEUSE_ENDPOINT=203.0.113.11:51820$' "$ROOT/etc/schleuse/schleuse.env" || fail "neuer Endpunkt"
grep -q '^SCHLEUSE_EMERGENCY_NAME=MacBook Air$' "$ROOT/etc/schleuse/schleuse.env" || fail "Einstellung verloren"

release v3 1
"$tmp/release/install.sh" >/dev/null 2>&1 && fail "kaputtes Update meldet Erfolg"
installed v2 || fail "kein Rollback auf v2"
grep -q '^v2 restore ' "$LOG" || fail "Datenbank nicht zurückgespielt"
echo "test-install: ok"
