#!/usr/bin/env bash
# Run once: sudo ./widget/killswitch/install.sh   (remove: ... --remove)
set -euo pipefail
PATH=/usr/bin:/bin:/usr/sbin:/sbin
here=$(cd "$(dirname "$0")" && pwd)
target=/usr/local/libexec/schleuse-killswitch
conf=/etc/schleuse-killswitch.conf
sudoers=/etc/sudoers.d/schleuse-killswitch

die() { echo "Abbruch: $1" >&2; exit 1; }
[ "$(id -u)" = 0 ] || die "mit sudo starten"
user=${SUDO_USER:-}
case $user in ""|root|*[!A-Za-z0-9._-]*) die "mit sudo aus deinem Benutzerkonto starten" ;; esac

if [ "${1:-}" = --remove ]; then
  [ ! -x "$target" ] || "$target" off
  rm -f "$target" "$conf" "$sudoers"
  echo "Kill Switch entfernt."
  exit 0
fi

tunnel=${2:-schleuse}
endpoint=$(sudo -u "$user" scutil --nc show "$tunnel" | sed -n 's/^ *RemoteAddress : //p')
server=${endpoint%:*} port=${endpoint##*:}
v4=$(ifconfig | sed -n 's/^[[:space:]]*inet \(10\.66\.0\.[0-9]*\) .*/\1/p' | head -1)
v6=$(ifconfig | sed -n 's/^[[:space:]]*inet6 \(fdd2:8840:f04b::[0-9a-f]*\) .*/\1/p' | head -1)
case $server in ""|*[!0-9a-fA-F.:]*) die "Server-Adresse des Tunnels „$tunnel“ nicht lesbar (nur IP-Adressen)" ;; esac
case $port in ""|*[!0-9]*) die "Port nicht lesbar" ;; esac
[ -n "$v4" ] && [ -n "$v6" ] || die "bitte zuerst den VPN verbinden"

install -d -o root -g wheel -m 755 /usr/local/libexec
install -o root -g wheel -m 755 "$here/schleuse-killswitch" "$target"
printf 'SERVER=%s\nPORT=%s\nTUNNEL4=%s\nTUNNEL6=%s\n' "$server" "$port" "$v4" "$v6" >"$conf"
chmod 644 "$conf"
"$target" rules | pfctl -n -f - 2>/dev/null || die "Regeln sind ungültig"

# Exactly these calls without a password, nothing else.
tmp=$(mktemp)
printf '%s ALL=(root) NOPASSWD: %s on, %s off, %s status, %s test\n' \
  "$user" "$target" "$target" "$target" "$target" >"$tmp"
visudo -cf "$tmp" >/dev/null || die "sudoers-Zeile ungültig"
install -o root -g wheel -m 440 "$tmp" "$sudoers"
rm -f "$tmp"
echo "Installiert. Server $server:$port, Tunnel $v4 und $v6."
