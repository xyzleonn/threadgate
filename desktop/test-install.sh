#!/usr/bin/env bash
# Tests install.sh with a home directory of its own. sudo, nmcli, systemctl
# and pkill are fakes, the config files a few lines of the real ones.
set -euo pipefail
cd "$(dirname "$0")"
fail() { echo "FAIL: $*" >&2; exit 1; }

GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH)
export GOCACHE GOMODCACHE GOPATH
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME=$tmp/home CALLS=$tmp/calls PROFILE=yes THREADGATE_ETC=$tmp/etc
unset XDG_CONFIG_HOME XDG_STATE_HOME
service=$THREADGATE_ETC/systemd/system/threadgate-killswitch.service
mkdir -p "$tmp/bin" "$HOME" "$(dirname "$service")"
printf '#!/bin/sh\necho "sudo $*" >> "$CALLS"\nexit "${SUDO_EXIT:-0}"\n' > "$tmp/bin/sudo"
printf '#!/bin/sh\n[ "$PROFILE" = yes ]\n' > "$tmp/bin/nmcli"
printf '#!/bin/sh\necho "pkill $*" >> "$CALLS"\nexit 1\n' > "$tmp/bin/pkill"
printf '#!/bin/sh\nexit "${ACTIVE:-1}"\n' > "$tmp/bin/systemctl"
chmod +x "$tmp/bin/"*
export PATH=$tmp/bin:$PATH

conf=$HOME/.config bin=$HOME/.local/bin/threadgate
fresh() {
  rm -rf "$conf"
  mkdir -p "$conf/quickshell" "$conf/hypr"
  cat > "$conf/quickshell/Bar.qml" <<'QML'
                Icon { visible: Bt.connected.length > 0 }
                Icon { visible: Night.active; text: "x"; size: 15 }
                Row { spacing: 7 }
QML
  cat > "$conf/quickshell/shell.qml" <<'QML'
        function focus(): void { Focus.toggle(); }
        function night(): void { Night.toggle(); }
    }
QML
  cat > "$conf/hypr/hyprland.lua" <<'LUA'
run(mod .. " + SHIFT + F", shell .. "focus",              "Desktop: Focus mode")
run(mod .. " + SHIFT + R", scripts .. "restart-shell",    "Desktop: Restart the shell")
-- From the settings window (Window rules). A broken one is skipped.
LUA
}
state() { (cd "$conf" && find quickshell hypr -type f -exec sha256sum {} + | sort -k2); }
run() { ./install.sh "$@" > "$tmp/out" 2>&1; }

# Without the rice only the program is installed.
run || fail "without rice: $(cat "$tmp/out")"
[[ -x $bin && $("$bin" version) != dev ]] || fail "program missing or without version"
[[ ! -e $conf/quickshell ]] || fail "created a config for a bar that is not there"
grep -q 'killswitch/install.sh' "$CALLS" || fail "kill switch not installed"

# With the rice, twice: the second run changes nothing.
fresh; before=$(state)
run || fail "first run: $(cat "$tmp/out")"
grep -q 'Vpn.toggle' "$conf/quickshell/Bar.qml" || fail "bar not patched"
grep -q 'ALT + V' "$conf/hypr/hyprland.lua" || fail "key missing"
grep -q 'name  = "threadgate"' "$conf/hypr/hyprland.lua" || fail "window rule missing"
for f in Vpn.qml VpnWindow.qml; do cmp -s "quickshell/$f" "$conf/quickshell/$f" || fail "$f missing"; done
grep -rq 'Vpn' "$HOME"/.local/state/threadgate-backup-*/quickshell/Bar.qml && fail "backup holds the new file"
ls "$HOME"/.local/state/threadgate-backup-*/hypr/hyprland.lua >/dev/null || fail "no backup"
after=$(state)
run || fail "second run: $(cat "$tmp/out")"
[[ $(state) == "$after" ]] || { diff <(echo "$after") <(state); fail "second run changed the config"; }

# A rice update resets one file only.
sed -i '/Vpn/d' "$conf/quickshell/shell.qml"
run || fail "after an update: $(cat "$tmp/out")"
[[ $(state) == "$after" ]] || fail "update not repaired"

# Changes next to our lines are kept, and nothing is added twice.
sed -i 's/Row { spacing: 7 }/Item { width: 9 }/; s/Bt.connected.length > 0/Bt.on/' "$conf/quickshell/Bar.qml"
edited=$(state)
run || fail "after an edit: $(cat "$tmp/out")"
[[ $(state) == "$edited" ]] || fail "touched an edited bar"
run --remove || fail "remove from an edited bar: $(cat "$tmp/out")"
grep -q 'Vpn' "$conf/quickshell/Bar.qml" && fail "left something in an edited bar"
grep -q 'Item { width: 9 }' "$conf/quickshell/Bar.qml" || fail "lost an edit"
fresh; run || fail "again: $(cat "$tmp/out")"

# Lines that someone changed are left for them, together with the component.
sed -i 's/Vpn.icon; size: 16/Vpn.icon; size: 20/' "$conf/quickshell/Bar.qml"
run --remove || fail "remove changed lines: $(cat "$tmp/out")"
grep -q 'von Hand' "$tmp/out" || fail "does not mention the rest"
[[ -e $conf/quickshell/Vpn.qml ]] || fail "removed a component in use"
fresh; run || fail "once more: $(cat "$tmp/out")"

# Removing restores the files byte by byte and asks nothing of a missing part.
touch "$service"
run --remove || fail "remove: $(cat "$tmp/out")"
[[ $(state) == "$before" ]] || fail "config differs after removal"
[[ ! -e $bin ]] || fail "program still there"
grep -q 'killswitch/install.sh --remove' "$CALLS" || fail "kill switch not removed"
rm "$service"; : > "$CALLS"
run --remove || fail "second remove: $(cat "$tmp/out")"
grep -q "^sudo" "$CALLS" && fail "sudo for nothing"

# A file without the anchor: say so and leave the whole bar alone.
fresh; echo "// something else" > "$conf/quickshell/Bar.qml"; before=$(state)
if run; then fail "unknown bar accepted"; fi
[[ $(state) == "$before" ]] || fail "half installed: $(cat "$tmp/out")"
grep -q 'Bar.qml' "$tmp/out" || fail "does not name the file"

# Missing optional window rule anchor: warn and skip only the rule.
fresh; sed -i '/Window rules/d' "$conf/hypr/hyprland.lua"
run || fail "missing rule anchor aborted install: $(cat "$tmp/out")"
grep -q 'Window-Rule wird ausgelassen' "$tmp/out" || fail "does not warn about skipped rule"
grep -q 'Vpn.toggle' "$conf/quickshell/Bar.qml" || fail "bar not patched when rule anchor missing"
grep -q 'ALT + V' "$conf/hypr/hyprland.lua" || fail "key missing when rule anchor missing"
grep -q 'name  = "threadgate"' "$conf/hypr/hyprland.lua" && fail "rule should have been skipped"

# Without a profile, or without wanting it, no kill switch.
fresh; : > "$CALLS"
PROFILE=no run || fail "without profile: $(cat "$tmp/out")"
grep -q 'threadgate import' "$tmp/out" || fail "no hint about the profile"
run --no-killswitch || fail "--no-killswitch: $(cat "$tmp/out")"
ACTIVE=0 run || fail "while it is on: $(cat "$tmp/out")"
grep -q '^sudo' "$CALLS" && fail "sudo used"
# If removing the kill switch fails, the program that can switch it off stays.
touch "$service"
if SUDO_EXIT=1 run --remove; then fail "hides a failed removal"; fi
[[ -x $bin ]] || fail "removed the program while the kill switch is still there"
if run --what; then fail "unknown option accepted"; fi
echo "Desktop install: ok"
