#!/usr/bin/env bash
# Installiert den Kill Switch von Threadgate. Schaltet ihn nicht ein.
#   sudo ./install.sh            installieren oder aktualisieren
#   sudo ./install.sh --remove   ausschalten und entfernen
set -euo pipefail
cd "$(dirname "$0")"

uuid=5d0c6c0e-7a52-4c0b-9a5e-6f1f0b7c8d21 # vpnclient.ProfileUUID
unit=threadgate-killswitch.service
rules=/etc/threadgate/killswitch.nft
service=/etc/systemd/system/$unit
polkit=/etc/polkit-1/rules.d/50-threadgate-killswitch.rules
fail() { echo "Fehler: $*" >&2; exit 1; }

[[ $EUID == 0 ]] || fail "bitte mit sudo starten"
if [[ ${1:-} == --remove ]]; then
  if [[ -e $service ]]; then systemctl stop "$unit"; fi
  rm -f "$rules" "$service" "$polkit"
  rmdir /etc/threadgate 2>/dev/null || true
  systemctl daemon-reload
  echo "Kill Switch ist aus und entfernt."
  exit 0
fi
[[ $# == 0 ]] || fail "unbekannte Option"
user=${SUDO_USER:-}
[[ $user =~ ^[a-z_][a-z0-9_-]*$ && $user != root ]] || fail "bitte als normaler Nutzer mit sudo starten"
if systemctl is-active --quiet "$unit"; then fail "zuerst ausschalten: threadgate killswitch off"; fi

profile=$(grep -lsx "uuid=$uuid" /etc/NetworkManager/system-connections/*.nmconnection | head -n1) ||
  fail "kein VPN-Profil, zuerst: threadgate import <datei>"
endpoint=$(sed -n 's/^endpoint=//p' "$profile")
if [[ $endpoint =~ ^([0-9]+(\.[0-9]+){3}):([0-9]+)$ ]]; then
  family=ip address=${BASH_REMATCH[1]} port=${BASH_REMATCH[3]}
elif [[ $endpoint =~ ^\[([0-9a-fA-F:]+)\]:([0-9]+)$ ]]; then
  family=ip6 address=${BASH_REMATCH[1]} port=${BASH_REMATCH[2]}
else
  fail "die Serveradresse im VPN-Profil ist keine IP-Adresse"
fi

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
sed -e "s/@FAMILY@/$family/" -e "s/@ADDRESS@/$address/" -e "s/@PORT@/$port/" killswitch.nft > "$tmp"
nft -c -f "$tmp" || fail "die Regeln sind ungültig"
install -Dm600 "$tmp" "$rules"
install -m644 "$unit" "$service"
sed "s/@USER@/$user/" killswitch.rules > "$tmp"
install -m644 "$tmp" "$polkit"
systemctl daemon-reload
echo "Installiert, noch nicht eingeschaltet. Einschalten: threadgate killswitch on"
