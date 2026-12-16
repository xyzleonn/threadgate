#!/usr/bin/env bash
# Run on the Mac: builds the Linux binary, copies the release to the server
# and runs install.sh there. Options go to install.sh, e.g. --dry-run.
set -euo pipefail
cd "$(dirname "$0")/.."
host=${SCHLEUSE_HOST:-schleuse}
make build
ssh "$host" 'install -d -m 700 /root/schleuse-release'
scp -q deploy/install.sh deploy/backup.sh deploy/restore-test.sh deploy/*.service deploy/*.timer \
  "$host:/root/schleuse-release/"
scp -q bin/schleuse-linux-amd64 "$host:/root/schleuse-release/schleuse"
# printf would turn "no options" into one empty option.
args=
[ $# -eq 0 ] || args=$(printf ' %q' "$@")
ssh "$host" "/root/schleuse-release/install.sh$args"
