#!/usr/bin/env bash
# Writes a snapshot and keeps the newest 14. Run by schleuse-backup.service.
set -euo pipefail
dir="${SCHLEUSE_BACKUP_DIR:-/var/lib/schleuse/backups}"
mkdir -p "$dir"
"${SCHLEUSE_BIN:-/usr/local/bin/schleuse}" backup "$dir/daily-$(date -u +%Y%m%d-%H%M%S).db"
# The names sort by date.
files=("$dir"/daily-*.db)
for ((i = 0; i < ${#files[@]} - 14; i++)); do rm -- "${files[i]}"; done
