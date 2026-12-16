#!/usr/bin/env bash
# Installs or updates Schleuse on the server. Run as root from the folder that
# holds this script and the Linux binary "schleuse". Safe to run again.
#
#   ./install.sh --dry-run                        show what would happen
#   ./install.sh --endpoint 203.0.113.10:51820    first installation
#   ./install.sh                                  update, rolls back if unhealthy
set -euo pipefail

src=$(cd "$(dirname "$0")" && pwd)
# ROOT moves every path into a test directory (see test-install.sh).
ROOT=${ROOT:-}
bin=$ROOT/usr/local/bin/schleuse
libdir=$ROOT/usr/local/lib/schleuse
unitdir=$ROOT/etc/systemd/system
envfile=$ROOT/etc/schleuse/schleuse.env
state=$ROOT/var/lib/schleuse
units="schleuse.service schleuse-backup.service schleuse-backup.timer"

dry=false
endpoint=
while [ $# -gt 0 ]; do
  case $1 in
  --dry-run) dry=true ;;
  --endpoint)
    endpoint=${2:?--endpoint braucht host:port}
    shift
    ;;
  *)
    echo "Unbekannte Option: $1" >&2
    exit 2
    ;;
  esac
  shift
done

say() { printf '%s\n' "$*"; }
run() {
  if $dry; then
    say "  würde ausführen: $*"
  else
    "$@"
  fi
}
# A missing precondition stops a real run and is only reported in a preview.
need() {
  if $dry; then
    say "  FEHLT: $1"
  else
    say "Abbruch: $1" >&2
    exit 1
  fi
}

say "Prüfe Voraussetzungen …"
[ -n "$ROOT" ] || [ "$(id -u)" = 0 ] || need "als root ausführen"
[ -f "$src/schleuse" ] || need "Binary $src/schleuse"
ip link show wg0 >/dev/null 2>&1 || need "WireGuard-Interface wg0 (docs/server-setup.md)"
grep -q 'dport 8787' "$ROOT/etc/nftables.conf" 2>/dev/null ||
  need "Firewall-Regel für Port 8787 auf wg0 in /etc/nftables.conf"
if [ ! -f "$envfile" ] && [ -z "$endpoint" ]; then
  need "--endpoint host:port (Adresse, die in die Geräte-Konfigurationen kommt)"
fi
case $endpoint in *[!A-Za-z0-9.:\[\]-]*) need "gültiger Endpunkt host:port" ;; esac

update=false
[ -x "$bin" ] && update=true
if $update; then say "Update einer bestehenden Installation."; else say "Erstinstallation."; fi

say "Nutzer …"
id schleuse >/dev/null 2>&1 ||
  run useradd --system --user-group --no-create-home --shell /usr/sbin/nologin schleuse

snapshot=
if $update; then
  say "Sichere den jetzigen Stand …"
  snapshot=$state/backups/pre-update-$(date -u +%Y%m%d-%H%M%S).db
  run install -d -m 700 "$state" "$state/backups"
  run chown schleuse:schleuse "$state" "$state/backups"
  [ -f "$state/schleuse.db" ] || snapshot=
  [ -z "$snapshot" ] || run runuser -u schleuse -- "$bin" backup -db "$state/schleuse.db" "$snapshot"
  run cp -p "$bin" "$bin.prev"
  for u in $units; do [ ! -f "$unitdir/$u" ] || run cp -p "$unitdir/$u" "$unitdir/$u.prev"; done
fi

say "Installiere Dateien …"
run install -d -m 755 "$ROOT/usr/local/bin" "$libdir" "$unitdir" "$ROOT/etc/schleuse"
# Replace by rename: the running binary cannot be overwritten in place.
run install -m 755 "$src/schleuse" "$bin.new"
run mv -f "$bin.new" "$bin"
run install -m 755 "$src/backup.sh" "$libdir/backup.sh"
run install -m 755 "$src/restore-test.sh" "$libdir/restore-test.sh"
for u in $units; do run install -m 644 "$src/$u" "$unitdir/$u"; done
if [ -n "$endpoint" ]; then
  if $dry; then
    say "  würde schreiben: $envfile (SCHLEUSE_ENDPOINT=$endpoint)"
  else
    # Keep whatever else was added to the file.
    other=$(grep -v '^SCHLEUSE_ENDPOINT=' "$envfile" 2>/dev/null || true)
    { printf 'SCHLEUSE_ENDPOINT=%s\n' "$endpoint"; [ -z "$other" ] || printf '%s\n' "$other"; } >"$envfile"
  fi
fi

healthy() {
  for _ in $(seq 1 "${HEALTH_TRIES:-20}"); do
    "$bin" health >/dev/null 2>&1 && return 0
    sleep "${HEALTH_WAIT:-1}"
  done
  return 1
}
activate() {
  systemctl daemon-reload &&
    systemctl enable schleuse.service &&
    systemctl restart schleuse.service &&
    healthy
}

say "Starte den Dienst …"
if $dry; then
  say "  würde ausführen: systemctl daemon-reload, enable, restart schleuse"
  say "  würde ausführen: schleuse health (bei Fehler zurück auf den alten Stand)"
  say "  würde ausführen: systemctl enable --now schleuse-backup.timer"
  say "Vorschau beendet, nichts wurde geändert."
  exit 0
fi

if activate; then
  systemctl enable --now schleuse-backup.timer
  say "Fertig: $("$bin" health)"
  exit 0
fi

say "Der neue Stand ist nicht gesund." >&2
systemctl stop schleuse.service || true
if ! $update; then
  say "Nichts zum Zurückrollen. Ursache: journalctl -u schleuse -n 50" >&2
  exit 1
fi
say "Rolle zurück …" >&2
mv -f "$bin.prev" "$bin"
for u in $units; do [ ! -f "$unitdir/$u.prev" ] || mv -f "$unitdir/$u.prev" "$unitdir/$u"; done
# The new version may have changed the database layout.
[ -z "$snapshot" ] || runuser -u schleuse -- "$bin" restore -db "$state/schleuse.db" "$snapshot"
if activate; then
  say "Alter Stand läuft wieder. Ursache: journalctl -u schleuse -n 50" >&2
else
  say "Auch der alte Stand startet nicht: journalctl -u schleuse -n 50" >&2
fi
exit 1
