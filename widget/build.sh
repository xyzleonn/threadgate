#!/usr/bin/env bash
# Tests, builds and bundles the menu bar app into widget/build/Threadgate.app.
set -euo pipefail
cd "$(dirname "$0")"
# SwiftUI macros need the full Xcode, not only the command line tools.
export DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
./killswitch/test.sh
swift test
swift build -c release
app=build/Threadgate.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
icons=$(mktemp -d)/AppIcon.iconset
swift Scripts/icon.swift "$icons"
iconutil -c icns "$icons" -o "$app/Contents/Resources/AppIcon.icns"
cp "$(swift build -c release --show-bin-path)/SchleuseBar" "$app/Contents/MacOS/Threadgate"
cp Info.plist "$app/Contents/Info.plist"
# The Documents folder adds attributes that codesign refuses.
xattr -cr "$app"
# Ad-hoc signature: enough for your own Mac.
codesign --force --sign - "$app"
echo "Gebaut: $PWD/$app"
