#!/usr/bin/env bash
# Run on the Mac: switches the DNS blocker on the server on or off.
#
#   ./deploy/blocklist.sh            install or update, then load the lists
#   ./deploy/blocklist.sh --remove   switch it off
set -euo pipefail
cd "$(dirname "$0")"
host=${SCHLEUSE_HOST:-schleuse}

case ${1:-} in
--remove)
  ssh "$host" 'systemctl disable --now schleuse-blocklist.timer schleuse-blocklist-apply.path schleuse-blocklist-apply.service && /usr/local/lib/schleuse/blocklist.sh --remove'
  ;;
"")
  ssh "$host" 'install -d -m 700 /root/schleuse-release && install -d /usr/local/lib/schleuse /etc/schleuse'
  scp -q server/blocklist.sh schleuse-blocklist.service schleuse-blocklist.timer schleuse-blocklist-apply.* "$host:/root/schleuse-release/"
  ssh "$host" 'set -e
    command -v curl >/dev/null || apt-get install -y curl
    cd /root/schleuse-release
    install -m 755 blocklist.sh /usr/local/lib/schleuse/blocklist.sh
    install -m 644 schleuse-blocklist.service schleuse-blocklist.timer schleuse-blocklist-apply.* /etc/systemd/system/
    systemctl daemon-reload
    /usr/local/lib/schleuse/blocklist.sh
    systemctl enable --now schleuse-blocklist.timer schleuse-blocklist-apply.path
    systemctl enable schleuse-blocklist-apply.service'
  ;;
*)
  echo "Unbekannte Option: $1" >&2
  exit 2
  ;;
esac
