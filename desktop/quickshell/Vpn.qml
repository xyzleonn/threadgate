pragma Singleton
import Quickshell
import Quickshell.Io
import QtQuick

// Threadgate VPN. "threadgate watch" writes a JSON line for every change; this
// file only shows it. Source: desktop/ in the threadgate repository.
Singleton {
    id: root
    readonly property string bin: Quickshell.env("HOME") + "/.local/bin/threadgate"

    // missing, disconnected, connecting, checking, secured, unreachable,
    // disconnecting, error, or empty while nothing is known
    property string state: ""
    // the kill switch blocks everything outside the tunnel
    property bool killSwitch: false
    readonly property bool available: state !== "" && state !== "missing"
    readonly property bool secured: state === "secured"
    readonly property bool problem: state === "unreachable" || state === "error"
    readonly property bool off: state === "disconnected"
    readonly property string icon: secured ? "󰕥" : off && killSwitch ? "󰦝" : problem ? "󰻌" : off ? "󰦞" : "󰒙"
    readonly property color color: secured ? Theme.primary : problem || (off && killSwitch) ? Theme.error : off ? Theme.muted : Theme.tertiary

    function toggle() { if (!switching.running) switching.running = true; }
    property bool window: false
    // a right click on the shield, see VpnWindow.qml
    function dashboard() { window = true; }
    function terminal() { UI.run(["foot", "-a", "rice-tool", bin]); }

    function notify(title, body, urgency) {
        UI.run(["notify-send", "-a", "Threadgate", "-u", urgency ?? "normal", "-i", "network-vpn", title, body]);
    }
    function read(line) {
        let update;
        try { update = JSON.parse(line); } catch (e) { return; }
        state = update.state;
        killSwitch = update.killSwitch ?? false;
        if (update.event === "interrupted") notify("VPN interrupted", "The server does not answer.");
        else if (update.event === "recovered") notify("VPN is back", "The server answers again.");
        else if (update.event === "dropped") notify("VPN is off", killSwitch
            ? "The tunnel went down. The kill switch blocks the internet. Click the shield to reconnect."
            : "The tunnel went down. Your traffic now runs without the VPN.", "critical");
    }

    LazyLoader { active: root.window; VpnWindow {} }

    Process {
        id: watch
        running: true
        command: [root.bin, "watch"]
        stdout: SplitParser { onRead: line => root.read(line) }
        onRunningChanged: if (!running) {
            // never keep showing "secured" without a source
            if (root.available) root.state = "error";
            again.start();
        }
    }
    Timer { id: again; interval: 5000; onTriggered: watch.running = true }

    Process {
        id: switching
        command: [root.bin, "toggle"]
        onExited: code => { if (code !== 0) root.notify("VPN needs attention", "Switching it did not fully work. Right-click the shield for details."); }
    }
}
