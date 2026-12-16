#!/usr/bin/env bash
# Tests, builds and bundles the menu bar app into widget/build/Schleuse.app.
set -euo pipefail
cd "$(dirname "$0")"
# SwiftUI macros need the full Xcode, not only the command line tools.
export DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
swift test
swift build -c release
app=build/Schleuse.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS"
cp "$(swift build -c release --show-bin-path)/SchleuseBar" "$app/Contents/MacOS/Schleuse"
cp Info.plist "$app/Contents/Info.plist"
# Ad-hoc signature: enough for your own Mac.
codesign --force --sign - "$app"
echo "Gebaut: $PWD/$app"
