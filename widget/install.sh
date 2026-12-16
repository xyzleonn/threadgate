#!/usr/bin/env bash
# Builds Schleuse.app, puts it into /Applications and starts it.
set -euo pipefail
cd "$(dirname "$0")"
./build.sh
pkill -x Schleuse || true
rm -rf /Applications/Schleuse.app
cp -R build/Schleuse.app /Applications/
open /Applications/Schleuse.app
echo "Installiert: /Applications/Schleuse.app"
