#!/usr/bin/env bash
# Exercises blocklist.sh with stubbed downloads and system tools.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/lists" "$tmp/root/etc/unbound/unbound.conf.d" "$tmp/root/etc/schleuse"
export ROOT=$tmp/root LOG=$tmp/log LISTS_DIR=$tmp/lists BLOCKLIST_MIN=3
export BLOCKLIST_LISTS="ublock=https://lists.example/filters easylist=https://lists.example/hosts"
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
printf '#!/bin/sh\necho "systemd-run $*" >>"$LOG"\n' >"$tmp/bin/systemd-run"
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

# What the panel asks for: exceptions, lists switched off, a manual update.
request=$ROOT/var/lib/schleuse/blocklist.request
status=$ROOT/var/lib/schleuse-blocklist/status
mkdir -p "$(dirname "$request")"
printf '0.0.0.0 hosts.example\n' >"$tmp/lists/hosts"
"$here/server/blocklist.sh" >/dev/null
says() { grep -qx "$1" "$status" || fail "status misses: $1"; }
says 'state ok'
says 'count 7'

printf 'rev 1\nrefresh 0\nallow ads.example\nallow x" evil\n' >"$request"
mv "$tmp/lists" "$tmp/away"
"$here/server/blocklist.sh" --apply >/dev/null || fail "applying needed a download"
! grep -q '"ads.example."' "$conf" || fail "exception from the panel ignored"
[ "$(grep -c evil "$conf")" = 0 ] || fail "request text reached the config"
says 'rev 1'
says 'count 6'

printf 'rev 2\nrefresh 0\noff easylist\n' >"$request"
"$here/server/blocklist.sh" --apply >/dev/null
! grep -q '"hosts.example."' "$conf" || fail "switched off list still blocks"
says 'rev 2'

printf 'rev 3\nrefresh 1\n' >"$request"
! "$here/server/blocklist.sh" --apply >/dev/null 2>&1 || fail "an update without lists passed"
says 'state failed'
says 'rev 3'
says 'count 6'
mv "$tmp/away" "$tmp/lists"
printf '0.0.0.0 hosts.example\n0.0.0.0 fresh.example\n' >"$tmp/lists/hosts"
"$here/server/blocklist.sh" --apply >/dev/null
has 'local-zone: "fresh.example." always_nxdomain'
says 'refresh 1'

# An error page instead of a list must not replace the good copy.
printf '<html>503</html>\n' >"$tmp/lists/hosts"
! "$here/server/blocklist.sh" >/dev/null 2>&1 || fail "accepted a page without rules"
"$here/server/blocklist.sh" --apply >/dev/null
has 'local-zone: "fresh.example." always_nxdomain'

# The panel's user must not be able to point root at another file.
printf '0.0.0.0 hosts.example\n' >"$tmp/lists/hosts"
printf 'rev 9\nallow tracker.example\n' >"$tmp/elsewhere"
ln -sf "$tmp/elsewhere" "$request"
"$here/server/blocklist.sh" --apply >/dev/null
has 'local-zone: "tracker.example." always_nxdomain'

# A pause lifts the block for a while and arranges its own end.
rm "$request"
"$here/server/blocklist.sh" >/dev/null
until=$(($(date +%s) + 600))
printf 'rev 20\nrefresh 0\npause %s\n' "$until" >"$request"
: >"$LOG"
"$here/server/blocklist.sh" --apply >/dev/null
[ "$(grep -c always_nxdomain "$conf")" = 0 ] || fail "paused but still blocking"
[ "$(grep -c blocker.threadgate "$conf")" = 0 ] || fail "paused but claims to be active"
says "paused $until"
says 'rev 20'
grep -q 'systemd-run .*--on-active=.*blocklist.sh --apply' "$LOG" || fail "end of the pause not scheduled"

# Over, or implausibly long: block again.
for stamp in 1 $(($(date +%s) + 999999)); do
  printf 'rev 21\nrefresh 0\npause %s\n' "$stamp" >"$request"
  "$here/server/blocklist.sh" --apply >/dev/null
  has 'local-zone: "tracker.example." always_nxdomain'
  says 'paused 0'
done

"$here/server/blocklist.sh" --remove >/dev/null
[ ! -e "$conf" ] || fail "remove left the list"
[ ! -e "$status" ] || fail "remove left the status"
echo "test-blocklist: ok"
