#!/usr/bin/env bash
# Blocks ad, tracker and malware domains in Unbound with the lists that
# uBlock Origin uses. Only rules that block a whole domain can be taken over:
# a resolver sees names, not pages or paths.
#
#   blocklist.sh            download the lists and apply them
#   blocklist.sh --apply    apply the panel's choices to the cached lists
#   blocklist.sh --remove   stop blocking
#
# The panel can also pause blocking for a while.
#
# Exceptions come from the panel and from /etc/schleuse/dns-allow.txt, one
# domain per line.
set -euo pipefail

ROOT=${ROOT:-}
conf=$ROOT/etc/unbound/unbound.conf.d/schleuse-blocklist.conf
allow=$ROOT/etc/schleuse/dns-allow.txt
# Written by the panel, which runs without any rights over Unbound.
request=$ROOT/var/lib/schleuse/blocklist.request
paused=0
data=$ROOT/var/lib/schleuse-blocklist
status=$data/status
minimum=${BLOCKLIST_MIN:-5000}
assets=https://ublockorigin.github.io/uAssets
# id=address. The panel can switch ids off; it cannot add addresses.
lists=${BLOCKLIST_LISTS:-"
ublock=$assets/filters/filters.txt
ublock=$assets/filters/privacy.txt
badware=$assets/filters/badware.txt
easylist=$assets/thirdparties/easylist.txt
easyprivacy=$assets/thirdparties/easyprivacy.txt
peterlowe=https://pgl.yoyo.org/adservers/serverlist.php?hostformat=hosts&showintro=0&mimetype=plaintext
urlhaus=https://malware-filter.gitlab.io/malware-filter/urlhaus-filter-hosts-online.txt
"}
mode=${1:-update}
set -f # list addresses contain "?"

if [ "$mode" = --remove ]; then
  rm -f "$conf" "$status"
  systemctl reload unbound
  echo "Blocker entfernt."
  exit 0
fi

umask 022
mkdir -p "$data/lists"
# The daily update and a change from the panel must not run at once.
if command -v flock >/dev/null; then
  exec 9>"$data/lock"
  flock 9
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Copies the request; a link would let the panel's user choose what root reads.
read_request() {
  if [ -f "$request" ] && [ ! -L "$request" ]; then head -c 65536 "$request"; fi
}
number() { # key file
  local n
  n=$(sed -n "s/^$1 \([0-9]\{1,12\}\)$/\1/p" "$2" 2>/dev/null | head -n 1)
  echo "${n:-0}"
}
report() { # state count
  {
    echo "state $1"
    echo "count $2"
    echo "rev $rev"
    echo "refresh $done_refresh"
    echo "paused $paused"
    echo "updated $(number updated "$data/updated")"
  } >"$tmp/status"
  install -m 644 "$tmp/status" "$status"
}
fail() {
  report failed "$(number count "$status")"
  echo "Abbruch: $1 Der bisherige Stand bleibt." >&2
  exit 1
}

apply() {
  rm -f "$tmp"/rules* "$tmp"/new* "$tmp"/blocked "$tmp"/excepted "$tmp"/previous
  rev=$(number rev "$tmp/request")
  refresh=$(number refresh "$tmp/request")
  done_refresh=$(number refresh "$status")
  # Never longer than an hour, whatever the request says.
  local now
  now=$(date +%s)
  paused=$(number pause "$tmp/request")
  { [ "$paused" -gt "$now" ] && [ "$paused" -le $((now + 3600)) ]; } || paused=0

  local entry id url file k=0 last="" hosts="" wanted=() cached=()
  for entry in $lists; do
    id=${entry%%=*}
    url=${entry#*=}
    if [ "$id" = "$last" ]; then k=$((k + 1)); else k=0 last=$id; fi
    hosts+="${url#https://}"$'\n'
    ! grep -qx "off $id" "$tmp/request" || continue
    file=$data/lists/$id.$k
    wanted+=("$file")
    if [ "$mode" = update ] || [ "$refresh" != "$done_refresh" ] || [ ! -f "$file" ]; then
      curl -fsSL --proto '=https' --max-time 120 --max-filesize 30000000 -o "$tmp/new$id.$k" "$url" ||
        fail "Liste nicht geladen: $url."
      grep -qE '^(\|\||@@\|\||0\.0\.0\.0|127\.0\.0\.1)' "$tmp/new$id.$k" ||
        fail "Keine Regeln in der Liste: $url."
      cached+=("$id.$k")
    fi
  done

  # All lists or none: a partial result would quietly unblock things.
  if [ ${#cached[@]} -gt 0 ]; then
    for file in "${cached[@]}"; do install -m 644 "$tmp/new$file" "$data/lists/$file"; done
    echo "updated $(date +%s)" >"$data/updated"
  fi
  k=0
  for file in ${wanted[@]+"${wanted[@]}"}; do
    k=$((k + 1))
    cp "$file" "$tmp/rules$k"
    echo >>"$tmp/rules$k"
  done
  [ "$k" -gt 0 ] || : >"$tmp/rules0"

  # The lists are foreign input. Only names made of these characters get through,
  # so nothing in them can end a line of the config or add an option to it.
  set +f
  cat "$tmp"/rules* | tr -d '\r' | tr '[:upper:]' '[:lower:]' | awk -v blocked="$tmp/blocked" -v excepted="$tmp/excepted" '
  function valid(d) {
    return length(d) <= 253 && d ~ /^([a-z0-9_]([a-z0-9_-]*[a-z0-9_])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/
  }
  # An exception with options is meant for some pages or request types only, so
  # it does not lift the block for the whole network.
  /^@@\|\|[^\/^$*]+\^$/ { d = substr($0, 5); sub(/\^.*/, "", d); if (valid(d)) print d > excepted; next }
  /^\|\|[^\/^$*]+\^(\$(all|doc|document))?$/ { d = substr($0, 3); sub(/\^.*/, "", d); if (valid(d)) print d > blocked; next }
  /^(0\.0\.0\.0|127\.0\.0\.1)[ \t]+[^ \t]+$/ { if (valid($2) && $2 != "localhost.localdomain") print $2 > blocked }
'
  set -f
  touch "$tmp/blocked" "$tmp/excepted"

  # Your exceptions and the hosts the lists come from.
  {
    printf '%s' "$hosts" | sed 's|/.*||'
    {
      sed -n 's/^allow //p' "$tmp/request"
      [ ! -f "$allow" ] || sed -e 's/#.*//' -e 's/[[:space:]]//g' "$allow"
    } | tr '[:upper:]' '[:lower:]' | grep -E '^[a-z0-9_.-]+$' || true
  } | sort -u >"$tmp/allow"

  {
    echo "# Written by blocklist.sh. Do not edit: changes are overwritten."
    echo "server:"
    # The app resolves this name to see whether the blocker answers it.
    echo '    local-zone: "threadgate.home.arpa." static'
    echo '    local-data: "blocker.threadgate.home.arpa. A 10.66.0.1"'
  sort -u "$tmp/blocked" | awk -v allowfile="$tmp/allow" -v exceptfile="$tmp/excepted" '
    function below(d, set,    s) {
      for (s = d; s != ""; ) {
        if (s in set) return 1
        if (!sub(/^[^.]*\./, "", s)) break
      }
      return 0
    }
    BEGIN {
      while ((getline d < allowfile) > 0) allowed[d] = 1
      while ((getline d < exceptfile) > 0) skip[d] = 1
    }
    !below($0, allowed) && !($0 in skip) { block[$0] = 1; print "    local-zone: \"" $0 ".\" always_nxdomain" }
    END {
      # An exception below a blocked domain needs its own way through.
      for (d in allowed) { p = d; if (sub(/^[^.]*\./, "", p) && below(p, block)) print "    local-zone: \"" d ".\" always_transparent" }
    }
  '
  } >"$tmp/conf"

  count=$(grep -c always_nxdomain "$tmp/conf" || true)
  # With every list on, a small result means something went wrong upstream.
  if ! grep -q '^off ' "$tmp/request"; then
    [ "$count" -ge "$minimum" ] || fail "Nur $count Domains, erwartet mindestens $minimum."
  fi

  mkdir -p "$(dirname "$conf")"
  [ ! -f "$conf" ] || cp "$conf" "$tmp/previous"
  # Without the marker the app reports the blocker as off, which it is.
  [ "$paused" = 0 ] || printf '# Paused.\nserver:\n' >"$tmp/conf"
  restore() {
    if [ -f "$tmp/previous" ]; then cp "$tmp/previous" "$conf"; else rm -f "$conf"; fi
  }
  install -m 644 "$tmp/conf" "$conf"
  if ! unbound-checkconf >/dev/null; then
    restore
    fail "Unbound lehnt die Liste ab."
  fi
  if ! systemctl reload unbound; then
    restore
    systemctl restart unbound
    fail "Unbound ließ sich nicht neu laden."
  fi
  done_refresh=$refresh
  report ok "$count"
  if [ "$paused" = 0 ]; then
    echo "Blocker aktiv: $count Domains."
  else
    # After a restart of the server the apply service runs again and renews this.
    systemd-run --quiet --collect --on-active="$((paused - now))s" --unit="schleuse-blocklist-resume-$now-$rev" \
      "$ROOT/usr/local/lib/schleuse/blocklist.sh" --apply
    echo "Blocker pausiert."
  fi
}

# The panel may write again while this runs; systemd would not start it twice.
while :; do
  read_request >"$tmp/request"
  apply
  read_request | cmp -s - "$tmp/request" && break
  mode=--apply
done
