#!/usr/bin/env bash
# Blocks ad, tracker and malware domains in Unbound with the lists that
# uBlock Origin uses. Only rules that block a whole domain can be taken over:
# a resolver sees names, not pages or paths.
#
#   blocklist.sh            load the lists and apply them
#   blocklist.sh --remove   stop blocking
#
# /etc/schleuse/dns-allow.txt holds exceptions, one domain per line.
set -euo pipefail

ROOT=${ROOT:-}
conf=$ROOT/etc/unbound/unbound.conf.d/schleuse-blocklist.conf
allow=$ROOT/etc/schleuse/dns-allow.txt
minimum=${BLOCKLIST_MIN:-5000}
assets=https://ublockorigin.github.io/uAssets
urls=${BLOCKLIST_URLS:-"
$assets/filters/filters.txt
$assets/filters/badware.txt
$assets/filters/privacy.txt
$assets/thirdparties/easylist.txt
$assets/thirdparties/easyprivacy.txt
https://pgl.yoyo.org/adservers/serverlist.php?hostformat=hosts&showintro=0&mimetype=plaintext
https://malware-filter.gitlab.io/malware-filter/urlhaus-filter-hosts-online.txt
"}

if [ "${1:-}" = --remove ]; then
  rm -f "$conf"
  systemctl reload unbound
  echo "Blocker entfernt."
  exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# All lists or none: a partial result would quietly unblock things.
i=0
for url in $urls; do
  i=$((i + 1))
  curl -fsSL --proto '=https' --max-time 120 --max-filesize 30000000 -o "$tmp/list$i" "$url" || {
    echo "Abbruch: Liste nicht geladen: $url. Der bisherige Stand bleibt." >&2
    exit 1
  }
done

# The lists are foreign input. Only names made of these characters get through,
# so nothing in them can end a line of the config or add an option to it.
cat "$tmp"/list* | tr -d '\r' | tr '[:upper:]' '[:lower:]' | awk -v blocked="$tmp/blocked" -v excepted="$tmp/excepted" '
  function valid(d) {
    return length(d) <= 253 && d ~ /^([a-z0-9_]([a-z0-9_-]*[a-z0-9_])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/
  }
  # An exception with options is meant for some pages or request types only, so
  # it does not lift the block for the whole network.
  /^@@\|\|[^\/^$*]+\^$/ { d = substr($0, 5); sub(/\^.*/, "", d); if (valid(d)) print d > excepted; next }
  /^\|\|[^\/^$*]+\^(\$(all|doc|document))?$/ { d = substr($0, 3); sub(/\^.*/, "", d); if (valid(d)) print d > blocked; next }
  /^(0\.0\.0\.0|127\.0\.0\.1)[ \t]+[^ \t]+$/ { if (valid($2) && $2 != "localhost.localdomain") print $2 > blocked }
'
touch "$tmp/blocked" "$tmp/excepted"

# Your exceptions and the hosts the lists come from.
{
  for url in $urls; do
    host=${url#https://}
    echo "${host%%/*}"
  done
  [ ! -f "$allow" ] || sed -e 's/#.*//' -e 's/[[:space:]]//g' "$allow" | tr '[:upper:]' '[:lower:]' |
    grep -E '^[a-z0-9_.-]+$' || true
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
[ "$count" -ge "$minimum" ] || {
  echo "Abbruch: nur $count Domains, erwartet mindestens $minimum. Der bisherige Stand bleibt." >&2
  exit 1
}

mkdir -p "$(dirname "$conf")"
[ ! -f "$conf" ] || cp "$conf" "$tmp/previous"
restore() {
  if [ -f "$tmp/previous" ]; then cp "$tmp/previous" "$conf"; else rm -f "$conf"; fi
}
install -m 644 "$tmp/conf" "$conf"
if ! unbound-checkconf >/dev/null; then
  restore
  echo "Abbruch: Unbound lehnt die Liste ab. Der bisherige Stand bleibt." >&2
  exit 1
fi
if ! systemctl reload unbound; then
  restore
  systemctl restart unbound
  echo "Abbruch: Unbound ließ sich nicht neu laden. Der bisherige Stand bleibt." >&2
  exit 1
fi
echo "Blocker aktiv: $count Domains."
