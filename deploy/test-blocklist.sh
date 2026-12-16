#!/usr/bin/env bash
# Exercises blocklist.sh with stubbed downloads and system tools.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/lists" "$tmp/root/etc/unbound/unbound.conf.d" "$tmp/root/etc/schleuse"
export ROOT=$tmp/root LOG=$tmp/log LISTS_DIR=$tmp/lists BLOCKLIST_MIN=3
export BLOCKLIST_URLS="https://lists.example/filters https://lists.example/hosts"
export PATH="$tmp/bin:$PATH"
conf=$ROOT/etc/unbound/unbound.conf.d/schleuse-blocklist.conf

# curl stub: "-o <file> <url>" copies the fixture named like the URL.
cat >"$tmp/bin/curl" <<'STUB'
#!/bin/sh
while [ $# -gt 0 ]; do
  case $1 in -o) out=$2; shift ;; https://*) url=$1 ;; esac
  shift
done
cp "$LISTS_DIR/${url##*/}" "$out"
STUB
printf '#!/bin/sh\necho "systemctl $*" >>"$LOG"\n' >"$tmp/bin/systemctl"
printf '#!/bin/sh\nexit ${CHECKCONF:-0}\n' >"$tmp/bin/unbound-checkconf"
chmod +x "$tmp/bin"/*

cat >"$tmp/lists/filters" <<'LIST'
! comment
||ads.example^
||Tracker.Example^$all
||malware.example^$doc
||thirdparty.example^$third-party
||path.example/banner.js
||wild*.example^
||1.2.3.4^
||nodot^
example.org##.advert
||excepted.example^
@@||excepted.example^
# Exceptions with options apply to some pages or request types only.
||onesite.example^
@@||onesite.example^$domain=shop.example
||onetype.example^
@@||onetype.example^$script
||allowed.example^
||cdn.allowed.example^
||parent.example^
||inject.example^" local-data: "evil
LIST
printf '0.0.0.0 hosts.example\n127.0.0.1 localhost\r\n127.0.0.1 ads.example\r\n' >"$tmp/lists/hosts"
printf '# mine\nallowed.example\nok.parent.example\n' >"$ROOT/etc/schleuse/dns-allow.txt"

fail() { echo "test-blocklist: $1" >&2; exit 1; }
has() { grep -qxF "    $1" "$conf" || fail "missing: $1"; }

"$here/server/blocklist.sh" >/dev/null
for d in ads.example tracker.example malware.example hosts.example parent.example onesite.example onetype.example; do
  has "local-zone: \"$d.\" always_nxdomain"
done
has 'local-zone: "ok.parent.example." always_transparent'
has 'local-data: "blocker.threadgate.home.arpa. A 10.66.0.1"'
[ "$(grep -c always_nxdomain "$conf")" = 7 ] || fail "an unwanted rule was taken over"
[ "$(grep -c evil "$conf")" = 0 ] || fail "list text reached the config"
grep -q 'systemctl reload unbound' "$LOG" || fail "unbound not reloaded"

cp "$conf" "$tmp/good"
# A broken download, a rejected config or an almost empty result keep the old file.
rm "$tmp/lists/hosts"
! "$here/server/blocklist.sh" >/dev/null 2>&1 || fail "accepted a failed download"
printf '0.0.0.0 new.example\n' >"$tmp/lists/hosts"
! CHECKCONF=1 "$here/server/blocklist.sh" >/dev/null 2>&1 || fail "accepted a rejected config"
! BLOCKLIST_MIN=1000 "$here/server/blocklist.sh" >/dev/null 2>&1 || fail "accepted a tiny list"
cmp -s "$conf" "$tmp/good" || fail "old list was not kept"

"$here/server/blocklist.sh" --remove >/dev/null
[ ! -e "$conf" ] || fail "remove left the list"
echo "test-blocklist: ok"
