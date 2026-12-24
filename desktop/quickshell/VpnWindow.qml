import Quickshell
import Quickshell.Io
import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

// Threadgate in a window that looks like the year 2001, in the colors of the
// wallpaper. It only runs the threadgate command and shows what it prints.
// Source: desktop/ in the threadgate repository.
FloatingWindow {
    id: win
    title: "Threadgate"
    implicitWidth: 580
    implicitHeight: 600
    minimumSize: Qt.size(520, 520)
    color: "transparent"
    onVisibleChanged: if (!visible) Vpn.window = false

    readonly property color face: Theme.raised
    readonly property color light: Qt.lighter(face, 1.5)
    readonly property color dark: Qt.darker(face, 1.7)
    readonly property bool busy: job.running
    readonly property bool idle: Vpn.off || Vpn.state === "missing"
    property string details: ""
    property string version: ""
    property string file: "" // waits for the question whether to replace the profile

    readonly property var states: ({
        missing: "Kein VPN-Profil", disconnected: "Getrennt", connecting: "Verbindet …", checking: "Prüft …", secured: "Gesichert",
        unreachable: "Server antwortet nicht", disconnecting: "Trennt …", error: "Zustand unbekannt"
    })

    function say(text, color) {
        lines.append({ line: text, ink: String(color ?? Theme.text) });
        if (lines.count > 200) lines.remove(0, lines.count - 200);
        Qt.callLater(() => log.positionViewAtEnd());
    }
    function run(...args) {
        if (busy) return;
        // the path stays out of the window, the file name is enough
        say("$ threadgate " + args.map(a => a.replace(/^.*\//, "")).join(" "), Theme.primary);
        job.command = [Vpn.bin, ...args];
        job.running = true;
    }
    function take(path) {
        if (Vpn.state === "missing") run("import", path);
        else file = path;
    }

    ListModel { id: lines }
    Process {
        id: job
        stdout: SplitParser { onRead: line => win.say(line) }
        stderr: SplitParser { onRead: line => win.say(line, Theme.error) }
        onExited: if (Vpn.secured) ask.running = true
    }
    // Address and answer time are not part of "threadgate watch".
    Process {
        id: ask
        command: [Vpn.bin, "status"]
        stdout: StdioCollector { onStreamFinished: win.details = Vpn.secured ? text.split("\n")[0].split(" · ").slice(1).join(" · ") : "" }
    }
    Timer { interval: 5000; repeat: true; running: win.visible && Vpn.secured && !win.busy; triggeredOnStart: true; onTriggered: ask.running = true }
    Connections { target: Vpn; function onStateChanged() { if (!Vpn.secured) win.details = ""; } }
    Process {
        running: true
        command: [Vpn.bin, "version"]
        stdout: StdioCollector { onStreamFinished: win.version = text.trim() }
    }
    FileDialog {
        id: pick
        title: "WireGuard-Datei"
        nameFilters: ["WireGuard (*.conf)"]
        onAccepted: win.take(decodeURIComponent(String(selectedFile).replace(/^file:\/\//, "")))
    }
    Component.onCompleted: {
        say("Threadgate, VPN auf diesem PC", Theme.muted);
        say("Knöpfe drücken, hier steht das Ergebnis.", Theme.muted);
    }

    component Txt: Text {
        color: Theme.text
        font { family: Theme.mono; pixelSize: 13 }
        textFormat: Text.PlainText
        elide: Text.ElideRight
        verticalAlignment: Text.AlignVCenter
    }
    // Light from the top left, the other way round when it is sunken.
    component Bevel: Rectangle {
        property bool sunken: false
        color: win.face
        Rectangle { width: parent.width; height: 1; color: parent.sunken ? win.dark : win.light }
        Rectangle { width: 1; height: parent.height; color: parent.sunken ? win.dark : win.light }
        Rectangle { width: parent.width; height: 1; anchors.bottom: parent.bottom; color: parent.sunken ? win.light : win.dark }
        Rectangle { width: 1; height: parent.height; anchors.right: parent.right; color: parent.sunken ? win.light : win.dark }
    }
    component Push: Bevel {
        id: push
        property string text
        property bool strong: false
        signal clicked()
        implicitWidth: label.implicitWidth + 28
        implicitHeight: 30
        sunken: area.pressed
        activeFocusOnTab: true
        opacity: enabled ? 1 : 0.45
        gradient: Gradient {
            GradientStop { position: 0; color: push.strong ? Qt.lighter(Theme.primary, 1.12) : Qt.lighter(win.face, area.containsMouse ? 1.5 : 1.25) }
            GradientStop { position: 1; color: push.strong ? Qt.darker(Theme.primary, 1.12) : win.face }
        }
        Keys.onReturnPressed: clicked()
        Keys.onSpacePressed: clicked()
        Txt { id: label; anchors.centerIn: parent; text: push.text; color: push.strong ? Theme.ink : Theme.text; font.bold: push.strong }
        // the dotted line around whatever the keyboard is on
        Rectangle { anchors { fill: parent; margins: 3 } visible: push.activeFocus; color: "transparent"; border { width: 1; color: push.strong ? Theme.ink : Theme.muted } }
        MouseArea { id: area; anchors.fill: parent; hoverEnabled: true; onClicked: push.clicked() }
    }
    component Group: Item {
        id: group
        property string title
        default property alias content: inside.data
        Layout.fillWidth: true
        implicitHeight: inside.implicitHeight + 34
        Rectangle { anchors { fill: parent; topMargin: 8 } radius: 4; color: "transparent"; border { width: 1; color: Theme.alpha(Theme.primary, 0.45) } }
        Rectangle { x: 10; width: name.width + 10; height: 17; color: win.face; Txt { id: name; x: 5; text: group.title; color: Theme.primary } }
        RowLayout { id: inside; anchors { left: parent.left; right: parent.right; top: parent.top; margins: 12; topMargin: 22 } spacing: 10 }
    }

    Rectangle {
        anchors.fill: parent
        topLeftRadius: 9; topRightRadius: 9
        color: Qt.darker(Theme.primary, 1.35)
        focus: true
        Keys.onEscapePressed: if (win.file) win.file = ""; else Vpn.window = false

        // ---- title bar ----
        Rectangle {
            id: bar
            width: parent.width; height: 32
            topLeftRadius: 9; topRightRadius: 9
            gradient: Gradient {
                GradientStop { position: 0; color: Qt.darker(Theme.primary, 1.1) }
                GradientStop { position: 0.12; color: Qt.lighter(Theme.primary, 1.15) }
                GradientStop { position: 0.35; color: Theme.primary }
                GradientStop { position: 0.85; color: Theme.primary }
                GradientStop { position: 1; color: Qt.darker(Theme.primary, 1.3) }
            }
            DragHandler { target: null; onActiveChanged: if (active) win.startSystemMove() }
            Row {
                anchors { left: parent.left; leftMargin: 10; verticalCenter: parent.verticalCenter }
                spacing: 8
                Txt { text: "󰕥"; font { family: Theme.icons; pixelSize: 16 } color: Theme.ink }
                Txt { height: parent.height; text: win.title; color: Theme.ink; font.bold: true }
            }
            Rectangle {
                anchors { right: parent.right; rightMargin: 6; verticalCenter: parent.verticalCenter }
                width: 22; height: 22; radius: 4
                border { width: 1; color: Theme.ink }
                gradient: Gradient {
                    GradientStop { position: 0; color: Qt.lighter(Theme.error, close.containsMouse ? 1.25 : 1.1) }
                    GradientStop { position: 1; color: Qt.darker(Theme.error, close.pressed ? 1.6 : 1.25) }
                }
                Txt { anchors.centerIn: parent; text: "✕"; color: Theme.ink; font.bold: true }
                MouseArea { id: close; anchors.fill: parent; hoverEnabled: true; onClicked: Vpn.window = false }
            }
        }

        Rectangle {
            anchors { fill: parent; topMargin: bar.height; leftMargin: 3; rightMargin: 3; bottomMargin: 3 }
            color: win.face

            ColumnLayout {
                anchors { left: parent.left; right: parent.right; top: parent.top; bottom: foot.top; margins: 12 }
                spacing: 8

                Group {
                    title: "Verbindung"
                    Txt { text: Vpn.icon; font { family: Theme.icons; pixelSize: 38 } color: Vpn.color }
                    ColumnLayout {
                        spacing: 2
                        Txt { Layout.fillWidth: true; text: win.states[Vpn.state] ?? "…"; font { pixelSize: 17; bold: true } }
                        Txt { Layout.fillWidth: true; text: win.details || (Vpn.secured ? "…" : Vpn.off && Vpn.killSwitch ? "Internet gesperrt" : " "); color: Theme.muted }
                    }
                    Push {
                        strong: true
                        text: win.idle ? "Verbinden" : "Trennen"
                        enabled: !win.busy && Vpn.available
                        onClicked: win.run(Vpn.off ? "up" : "down")
                    }
                }
                Group {
                    title: "Schutz"
                    Bevel {
                        id: tick
                        sunken: true
                        // off always works, on needs a tunnel that answers
                        enabled: !win.busy && (Vpn.killSwitch || Vpn.secured)
                        opacity: enabled ? 1 : 0.45
                        activeFocusOnTab: true
                        implicitWidth: 20; implicitHeight: 20
                        color: Theme.surface
                        function flip() { win.run("killswitch", Vpn.killSwitch ? "off" : "on"); }
                        Keys.onSpacePressed: flip()
                        Keys.onReturnPressed: flip()
                        Txt { anchors.centerIn: parent; visible: Vpn.killSwitch; text: "✔"; color: Theme.primary; font.bold: true }
                        Rectangle { anchors.fill: parent; color: "transparent"; border { width: tick.activeFocus ? 2 : 1; color: over.containsMouse || tick.activeFocus ? Theme.primary : Theme.outline } }
                        // the text next to it counts as well
                        MouseArea { id: over; width: tick.width + 10 + about.width; height: about.height; anchors.verticalCenter: parent.verticalCenter; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: tick.flip() }
                    }
                    ColumnLayout {
                        id: about
                        spacing: 0
                        opacity: tick.opacity
                        Txt { Layout.fillWidth: true; text: "Kill Switch" }
                        Txt { Layout.fillWidth: true; text: tick.enabled || win.busy ? "Sperrt alles außerhalb des Tunnels" : "Geht erst an, wenn du verbunden bist"; color: Theme.muted; font.pixelSize: 12 }
                    }
                    Push { text: "Leak-Check"; enabled: !win.busy && Vpn.secured; onClicked: win.run("leakcheck") }
                }
                Group {
                    title: "Profil"
                    Txt {
                        Layout.fillWidth: true
                        text: Vpn.state === "missing" ? "Gerätedatei aus dem Panel übernehmen" : win.idle ? "Vorhanden" : "Vorhanden, zum Ersetzen erst trennen"
                        color: Theme.muted
                    }
                    Push { text: Vpn.state === "missing" ? "Importieren …" : "Ersetzen …"; enabled: !win.busy && win.idle; onClicked: pick.open() }
                }

                // ---- terminal ----
                Bevel {
                    Layout.fillWidth: true; Layout.fillHeight: true
                    sunken: true
                    color: Qt.darker(Theme.surface, Config.s.dark ? 1.6 : 1.04)
                    ListView {
                        id: log
                        anchors { fill: parent; margins: 10 }
                        clip: true
                        boundsBehavior: Flickable.StopAtBounds
                        model: lines
                        delegate: Txt { required property string line; required property string ink; width: log.width; text: line; color: ink; wrapMode: Text.Wrap; elide: Text.ElideNone }
                        footer: Row {
                            height: 20
                            Txt { height: parent.height; visible: !win.busy; text: "$ "; color: Theme.primary }
                            Rectangle {
                                anchors.verticalCenter: parent.verticalCenter
                                width: 8; height: 15; color: Theme.primary
                                SequentialAnimation on opacity {
                                    running: win.visible; loops: Animation.Infinite
                                    PropertyAction { value: 1 } PauseAnimation { duration: 550 }
                                    PropertyAction { value: 0 } PauseAnimation { duration: 550 }
                                }
                            }
                        }
                    }
                    Column { // scan lines
                        anchors { fill: parent; margins: 1 }
                        clip: true
                        spacing: 2
                        Repeater { model: Math.ceil(parent.height / 3); Rectangle { width: parent.width; height: 1; color: Theme.alpha(Theme.text, 0.025) } }
                    }
                }
            }

            // ---- status bar ----
            Bevel {
                id: foot
                anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
                height: 26
                RowLayout {
                    anchors { fill: parent; leftMargin: 10; rightMargin: 4 }
                    Txt { Layout.fillWidth: true; text: win.busy ? "Arbeitet …" : "Fertig"; color: Theme.muted; font.pixelSize: 12 }
                    Txt { text: win.version; color: Theme.muted; font.pixelSize: 12 }
                    Txt { text: "Dashboard"; color: Theme.primary; font { pixelSize: 12; underline: true } leftPadding: 10; rightPadding: 6; TapHandler { onTapped: Vpn.terminal() } }
                }
            }
        }

        // ---- question before the old key is lost ----
        Rectangle {
            anchors { fill: parent; topMargin: bar.height }
            visible: win.file !== ""
            color: Theme.alpha(Theme.surface, 0.7)
            MouseArea { anchors.fill: parent; hoverEnabled: true }
            Bevel {
                anchors.centerIn: parent
                width: 420; height: question.implicitHeight + 32
                Column {
                    id: question
                    anchors { left: parent.left; right: parent.right; top: parent.top; margins: 16 }
                    spacing: 14
                    Txt { width: parent.width; text: "VPN-Profil ersetzen?"; font { pixelSize: 15; bold: true } }
                    Txt { width: parent.width; wrapMode: Text.Wrap; elide: Text.ElideNone; text: "Der alte private Schlüssel ist danach weg und lässt sich nicht wiederherstellen. Hat der Server eine neue Adresse, starte danach ./desktop/install.sh für den Kill Switch." }
                    Row {
                        anchors.right: parent.right
                        spacing: 8
                        Push { text: "Abbrechen"; onClicked: win.file = "" }
                        Push { text: "Ersetzen"; strong: true; enabled: !win.busy && win.idle; onClicked: { const f = win.file; win.file = ""; win.run("import", "-replace", f); } }
                    }
                }
            }
        }
    }
}
