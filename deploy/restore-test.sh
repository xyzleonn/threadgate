#!/usr/bin/env bash
# Proves that the newest backup can be restored, without touching the live
# database: restores into a throwaway copy and lists its devices. As root.
set -euo pipefail
bin=/usr/local/bin/schleuse
latest=$(ls -1t /var/lib/schleuse/backups/*.db 2>/dev/null | head -n 1)
[ -n "$latest" ] || { echo "Kein Backup gefunden." >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
install -m 600 "$latest" "$tmp/backup.db"
chown -R schleuse:schleuse "$tmp"
runuser -u schleuse -- "$bin" restore -db "$tmp/restored.db" "$tmp/backup.db"
echo "Geräte im Backup $latest:"
runuser -u schleuse -- "$bin" devices -db "$tmp/restored.db"
