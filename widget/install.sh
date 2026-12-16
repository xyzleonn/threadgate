#!/usr/bin/env bash
# Builds Threadgate.app, puts it into /Applications and starts it.
set -euo pipefail
cd "$(dirname "$0")"
./build.sh
# The app was called Schleuse before; quit and remove that copy too.
for name in Threadgate Schleuse; do
  pkill -x "$name" || true
  # Opening right after quitting fails while the old process is still around.
  while pgrep -x "$name" >/dev/null; do sleep 0.3; done
done
rm -rf /Applications/Schleuse.app /Applications/Threadgate.app build/Schleuse.app
cp -R build/Threadgate.app /Applications/
open /Applications/Threadgate.app
echo "Installiert: /Applications/Threadgate.app"
