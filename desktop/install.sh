#!/usr/bin/env bash
# Installiert Threadgate auf dem CachyOS-PC: Programm, Leiste, Kill Switch.
# Kann jederzeit erneut laufen, etwa nach einem Update des Rice.
#   ./install.sh                   installieren oder aktualisieren
#   ./install.sh --no-killswitch   ohne Kill Switch, braucht kein sudo
#   ./install.sh --remove          alles entfernen, das VPN-Profil bleibt
set -euo pipefail
cd "$(dirname "$0")"
here=$PWD

etc=${THREADGATE_ETC:-/etc} # only the test changes this
uuid=5d0c6c0e-7a52-4c0b-9a5e-6f1f0b7c8d21 # vpnclient.ProfileUUID
bin=$HOME/.local/bin/threadgate
conf=${XDG_CONFIG_HOME:-$HOME/.config}
qml=(Vpn.qml VpnWindow.qml)
backup=${XDG_STATE_HOME:-$HOME/.local/state}/threadgate-backup-$(date +%Y%m%d-%H%M%S)
fail() { echo "Fehler: $*" >&2; exit 1; }

[[ $EUID != 0 ]] || fail "bitte als normaler Nutzer starten, nicht mit sudo"
remove='' killswitch=yes
case ${1:-} in
  '') ;;
  --remove) remove=yes ;;
  --no-killswitch) killswitch='' ;;
  *) fail "unbekannte Option $1" ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# What goes into the config of the rice. Every part names one line of the file
# as its anchor, so changes elsewhere in the file do no harm.
parts=(bar ipc key rule)
declare -A file=([bar]=quickshell/Bar.qml [ipc]=quickshell/shell.qml [key]=hypr/hyprland.lua [rule]=hypr/hyprland.lua)
declare -A mark=([bar]='Vpn.toggle()' [ipc]='Vpn.toggle()' [key]='shell .. "vpn"' [rule]='name  = "threadgate"')
declare -A anchor=([bar]='Icon { visible: Night.active;' [ipc]='function night(): void' [key]='"Desktop: Focus mode"' [rule]='-- From the settings window (Window rules)')
declare -A place=([bar]=before [ipc]=after [key]=after [rule]=before)
cat > "$tmp/bar" <<'QML'
                Icon {
                    visible: Vpn.available
                    text: Vpn.icon; size: 16; color: Vpn.color; height: 34
                    TapHandler { onTapped: Vpn.toggle() }
                    TapHandler { acceptedButtons: Qt.RightButton; onTapped: Vpn.dashboard() }
                }
QML
cat > "$tmp/ipc" <<'QML'
        function vpn(): void { Vpn.toggle(); }
QML
cat > "$tmp/key" <<'LUA'
run("CTRL + ALT + V",      shell .. "vpn",                "Desktop: VPN on or off")
LUA
cat > "$tmp/rule" <<'LUA'
hl.window_rule({
    name  = "threadgate",
    match = { class = "^rice-shell$", title = "^Threadgate$" },
    float = true, center = true, size = { 580, 600 },
    rounding = 0, border_size = 0, no_blur = true, no_shadow = true,
})
LUA

present() { grep -qsF -- "${mark[$1]}" "$conf/${file[$1]}"; }
fits() { [[ $(grep -cF -- "${anchor[$1]}" "$conf/${file[$1]}" 2>/dev/null) == 1 ]]; }
save() { # a file below the config directory
  mkdir -p "$backup/$(dirname "$1")"
  cp -p "$conf/$1" "$backup/$1"
}
insert() {
  save "${file[$1]}"
  anchor=${anchor[$1]} place=${place[$1]} awk '
    NR == FNR { text = text $0 "\n"; next }
    { hit = index($0, ENVIRON["anchor"]) }
    hit && ENVIRON["place"] == "before" { printf "%s", text }
    { print }
    hit && ENVIRON["place"] == "after" { printf "%s", text }' "$tmp/$1" "$conf/${file[$1]}" > "$tmp/new"
  cp "$tmp/new" "$conf/${file[$1]}"
}
take_out() { # only the exact lines that insert added
  awk '
    NR == FNR { want[++n] = $0; next }
    { have[++m] = $0 }
    END {
      for (i = 1; i <= m; i++) {
        for (k = 1; k <= n && have[i + k - 1] == want[k]; k++);
        if (k > n) i += n - 1; else print have[i]
      }
    }' "$tmp/$1" "$conf/${file[$1]}" > "$tmp/new"
  if ! cmp -s "$tmp/new" "$conf/${file[$1]}"; then
    save "${file[$1]}"
    cp "$tmp/new" "$conf/${file[$1]}"
  fi
}
# The bar starts its watcher again by itself and then uses the new program.
restart_watch() { pkill -x -f "$bin watch" || true; }

if [[ $remove ]]; then
  # First, while threadgate can still switch it off if this goes wrong.
  if [[ -e $etc/systemd/system/threadgate-killswitch.service ]]; then
    sudo "$here/killswitch/install.sh" --remove || fail "der Kill Switch ließ sich nicht entfernen, der Rest bleibt installiert"
  fi
  for p in "${parts[@]}"; do
    if present "$p"; then take_out "$p"; fi
    if present "$p"; then echo "Bitte von Hand entfernen: die Zeilen mit ${mark[$p]} in $conf/${file[$p]}"; fi
  done
  # Without this file the whole bar would fail to load if something still uses it.
  if ! grep -qsF 'Vpn.' "$conf"/quickshell/{Bar,shell}.qml; then rm -f "${qml[@]/#/$conf/quickshell/}"; fi
  rm -f "$bin"
  restart_watch
  echo "Threadgate ist entfernt. Dein VPN-Profil ist noch da, löschen mit: nmcli connection delete $uuid"
  exit 0
fi

command -v go >/dev/null || fail "Go fehlt: sudo pacman -S go"
version=$(git describe --tags --always --dirty 2>/dev/null || echo unbekannt)
(cd .. && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$tmp/threadgate" ./cmd/threadgate)

bar=''
skip_rule=''
if [[ -e $conf/quickshell/Bar.qml && -e $conf/hypr/hyprland.lua ]]; then
  bar=yes
  # Look at every file before touching the first.
  for p in "${parts[@]}"; do
    if ! present "$p" && ! fits "$p"; then
      if [[ $p == rule ]]; then
        echo "Hinweis: in $conf/${file[$p]} fehlt die Stelle mit: ${anchor[$p]} — Window-Rule wird ausgelassen." >&2
        skip_rule=yes
      else
        fail "in $conf/${file[$p]} fehlt die Stelle mit: ${anchor[$p]}  Es wurde nichts verändert."
      fi
    fi
  done
fi

install -Dm755 "$tmp/threadgate" "$bin"
if [[ $bar ]]; then
  for f in VpnWindow.qml Vpn.qml; do # each before the files that use it
    cmp -s "quickshell/$f" "$conf/quickshell/$f" && continue
    [[ ! -e $conf/quickshell/$f ]] || save "quickshell/$f"
    install -m644 "quickshell/$f" "$conf/quickshell/$f"
  done
  for p in "${parts[@]}"; do
    [[ $p == rule && $skip_rule ]] && continue
    present "$p" || insert "$p"
  done
  echo "Programm und Leiste sind installiert."
else
  echo "Programm ist installiert. Die Quickshell-Leiste gibt es hier nicht, sie wurde ausgelassen."
fi
restart_watch
[[ ! -d $backup ]] || echo "Alte Dateien: $backup"
case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo "Hinweis: $HOME/.local/bin fehlt in deinem PATH." ;; esac

if ! nmcli -g connection.uuid connection show "$uuid" >/dev/null 2>&1; then
  echo "Noch kein VPN-Profil. Übernimm es mit: threadgate import <datei>"
  if [[ $killswitch ]]; then echo "Starte danach dieses Skript erneut, dann kommt der Kill Switch dazu."; fi
elif [[ $killswitch ]]; then
  if systemctl is-active --quiet threadgate-killswitch.service 2>/dev/null; then
    echo "Der Kill Switch ist gerade an und bleibt, wie er ist."
  else
    sudo "$here/killswitch/install.sh"
  fi
fi
