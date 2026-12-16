#!/usr/bin/env bash
# Builds Schleuse.app, puts it into /Applications and starts it.
set -euo pipefail
cd "$(dirname "$0")"
./build.sh
pkill -x Schleuse || true
# Opening right after quitting fails while the old process is still around.
while pgrep -x Schleuse >/dev/null; do sleep 0.3; done
rm -rf /Applications/Schleuse.app
cp -R build/Schleuse.app /Applications/
open /Applications/Schleuse.app
echo "Installiert: /Applications/Schleuse.app"
