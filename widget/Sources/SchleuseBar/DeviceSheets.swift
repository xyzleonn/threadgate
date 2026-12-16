import AppKit
import SchleuseCore
import SwiftUI
import UniformTypeIdentifiers

private let kinds = [("phone", "Handy"), ("tablet", "Tablet"), ("laptop", "Laptop"), ("desktop", "PC"), ("other", "Anderes")]
private let modes = [
    ("full", "Alles über den VPN", "Das ganze Internet läuft über deinen Server."),
    ("vpn_only", "Nur Heimnetz von Threadgate", "Nur das VPN-Netz. Alles andere geht den normalen Weg."),
]

/// The server allows 40 characters.
private struct NameField: View {
    @Binding var name: String
    var body: some View {
        TextField("Name", text: $name, prompt: Text("Zum Beispiel „iPhone“"))
            .textFieldStyle(.roundedBorder)
            .controlSize(.large)
            .onChange(of: name) { if name.count > 40 { name = String(name.prefix(40)) } }
    }
}

private struct KindPicker: View {
    @Binding var kind: String
    var body: some View {
        Picker("Art", selection: $kind) {
            ForEach(kinds, id: \.0) { Text($0.1).tag($0.0) }
        }
        .pickerStyle(.segmented)
        .labelsHidden()
        .accessibilityLabel("Art")
    }
}

private struct ModePicker: View {
    @Binding var mode: String
    var body: some View {
        Picker("Was soll durch den VPN?", selection: $mode) {
            ForEach(modes, id: \.0) { value, label, text in
                VStack(alignment: .leading, spacing: 2) {
                    Text(label)
                    Text(text).font(.callout).foregroundStyle(Theme.secondary)
                }
                .padding(.bottom, 6)
                .tag(value)
            }
        }
        .pickerStyle(.radioGroup)
    }
}

private struct SheetFrame<Content: View>: View {
    let title: String
    var error: String?
    @ViewBuilder let content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(title).font(.title2.weight(.semibold)).foregroundStyle(Theme.text)
                .accessibilityAddTraits(.isHeader)
            if let error {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
                    .fixedSize(horizontal: false, vertical: true)
            }
            content
        }
        .padding(24)
        .frame(width: 440)
    }
}

/// Name and kind, then what goes through the VPN, then the QR code.
struct AddDeviceSheet: View {
    let panel: PanelModel
    @Environment(\.dismiss) private var dismiss
    @State private var step = 1
    @State private var name = ""
    @State private var kind = "phone"
    @State private var mode = "full"
    /// Holds a private key. It goes away with the sheet.
    @State private var setup: DeviceSetup?
    @State private var error: String?
    @State private var busy = false

    private var trimmed: String { name.trimmingCharacters(in: .whitespaces) }

    var body: some View {
        SheetFrame(title: setup == nil ? "Gerät hinzufügen" : "\(trimmed) einrichten", error: error) {
            Text("Schritt \(step) von 3").font(.callout).foregroundStyle(Theme.secondary)
            if let setup {
                SetupPane(setup: setup) { dismiss() }
            } else if step == 1 {
                NameField(name: $name).onSubmit { if !trimmed.isEmpty { step = 2 } }
                KindPicker(kind: $kind)
                HStack {
                    Spacer()
                    Button("Abbrechen", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction)
                    Button("Weiter") { step = 2 }
                        .keyboardShortcut(.defaultAction)
                        .disabled(trimmed.isEmpty)
                }
            } else {
                ModePicker(mode: $mode)
                HStack {
                    if busy { ProgressView().controlSize(.small) }
                    Spacer()
                    Button("Zurück") { step = 1 }.keyboardShortcut(.cancelAction).disabled(busy)
                    Button("Gerät anlegen", action: create).keyboardShortcut(.defaultAction).disabled(busy)
                }
            }
        }
        .interactiveDismissDisabled(busy || setup != nil)
    }

    private func create() {
        guard !busy else { return }
        busy = true
        error = nil
        let name = trimmed, kind = kind, mode = mode
        Task {
            defer { busy = false }
            do throws(PanelError) {
                setup = try await panel.perform { client, cookie throws(PanelError) in
                    try await client.createDevice(name: name, kind: kind, mode: mode, cookie: cookie)
                }
                step = 3
            } catch {
                self.error = error == .offline
                    ? "\(error.message) Sieh in der Liste nach, bevor du es noch mal versuchst."
                    : error.message
                step = 1
            }
        }
    }
}

struct DeviceSheet: View {
    private enum Screen { case edit, delete, reissue }

    let panel: PanelModel
    /// A copy, so live updates do not overwrite what is being typed.
    let device: PanelDevice
    @Environment(\.dismiss) private var dismiss
    @State private var screen = Screen.edit
    @State private var name: String
    @State private var kind: String
    @State private var mode: String
    @State private var setup: DeviceSetup?
    @State private var error: String?
    @State private var busy = false

    init(panel: PanelModel, device: PanelDevice) {
        self.panel = panel
        self.device = device
        _name = State(initialValue: device.name)
        _kind = State(initialValue: device.kind)
        _mode = State(initialValue: device.mode ?? "full")
    }

    private var title: String {
        if setup != nil { return "\(device.name) einrichten" }
        return switch screen {
        case .edit: device.name
        case .delete: "\(device.name) löschen?"
        case .reissue: "\(device.name) neu einrichten"
        }
    }

    private var paused: Bool { device.status == "paused" }

    var body: some View {
        SheetFrame(title: title, error: error) {
            if let setup {
                SetupPane(setup: setup) { dismiss() }
            } else {
                switch screen {
                case .edit: editor
                case .delete: confirmation(
                    "Die Konfiguration auf dem Gerät funktioniert danach nicht mehr. Das lässt sich nicht rückgängig machen.",
                    action: "Gerät löschen", role: .destructive, perform: remove)
                case .reissue:
                    confirmation(
                        "Es entstehen neue Schlüssel. Die alte Konfiguration ist danach sofort ungültig, die IP bleibt.",
                        action: "Neue Schlüssel erzeugen", perform: reissue)
                }
            }
        }
        .interactiveDismissDisabled(busy || setup != nil)
    }

    @ViewBuilder private var editor: some View {
        NameField(name: $name)
        KindPicker(kind: $kind)
        HStack {
            Button(paused ? "Fortsetzen" : "Pausieren", action: togglePause)
            Button("Neu einrichten …") { screen = .reissue }
            Button(role: .destructive) { screen = .delete } label: { Text("Löschen …").foregroundStyle(Theme.danger) }
        }
        .disabled(busy)
        Divider()
        HStack {
            if busy { ProgressView().controlSize(.small) }
            Spacer()
            Button("Abbrechen", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction).disabled(busy)
            Button("Speichern", action: save)
                .keyboardShortcut(.defaultAction)
                .disabled(busy || name.trimmingCharacters(in: .whitespaces).isEmpty)
        }
    }

    @ViewBuilder private func confirmation(
        _ text: String, action: String, role: ButtonRole? = nil, perform: @escaping () -> Void
    ) -> some View {
        Text(text).foregroundStyle(Theme.text).fixedSize(horizontal: false, vertical: true)
        if screen == .reissue { ModePicker(mode: $mode) }
        HStack {
            if busy { ProgressView().controlSize(.small) }
            Spacer()
            Button("Abbrechen", role: .cancel) { screen = .edit }.keyboardShortcut(.cancelAction).disabled(busy)
            Button(action, role: role, action: perform)
                .tint(role == .destructive ? Theme.danger : nil)
                .disabled(busy)
        }
    }

    private func run(_ work: @escaping @MainActor (Int) async throws(PanelError) -> Void) {
        guard !busy, let id = device.number else { return }
        busy = true
        error = nil
        Task {
            defer { busy = false }
            do throws(PanelError) { try await work(id) } catch { self.error = error.message }
        }
    }

    private func save() {
        let name = name.trimmingCharacters(in: .whitespaces), kind = kind
        run { id throws(PanelError) in
            try await panel.perform { client, cookie throws(PanelError) in
                try await client.updateDevice(id, name: name, kind: kind, cookie: cookie)
            }
            dismiss()
        }
    }

    private func togglePause() {
        let pause = !paused
        run { id throws(PanelError) in
            try await panel.perform { client, cookie throws(PanelError) in
                try await client.setPaused(id, pause, cookie: cookie)
            }
            dismiss()
        }
    }

    private func remove() {
        run { id throws(PanelError) in
            try await panel.perform { client, cookie throws(PanelError) in
                try await client.deleteDevice(id, cookie: cookie)
            }
            dismiss()
        }
    }

    private func reissue() {
        let mode = mode
        run { id throws(PanelError) in
            setup = try await panel.perform { client, cookie throws(PanelError) in
                try await client.reissueDevice(id, mode: mode, cookie: cookie)
            }
        }
    }
}

/// Shown exactly once: the private key is not stored anywhere.
struct SetupPane: View {
    let setup: DeviceSetup
    let done: () -> Void
    @State private var message: String?

    var body: some View {
        VStack(spacing: 14) {
            Text("Scanne den Code mit der WireGuard-App. Er wird nur dieses eine Mal angezeigt.")
                .foregroundStyle(Theme.text)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            if let code = NSImage(data: Data(setup.qrSvg.utf8)) {
                Image(nsImage: code)
                    .resizable()
                    .interpolation(.none)
                    .aspectRatio(1, contentMode: .fit)
                    .frame(width: 260, height: 260)
                    .clipShape(.rect(cornerRadius: 12))
                    .accessibilityLabel("QR-Code mit der Konfiguration für das neue Gerät")
            } else {
                Text("Der QR-Code lässt sich nicht anzeigen. Sichere die Datei.").foregroundStyle(Theme.danger)
            }
            HStack {
                Button("Datei sichern …", systemImage: "square.and.arrow.down", action: save)
                Button("Text kopieren", systemImage: "doc.on.doc", action: copy)
            }
            if let message { Text(message).font(.callout).foregroundStyle(Theme.secondary) }
            HStack {
                Spacer()
                Button("Fertig", action: done).buttonStyle(.glassProminent).controlSize(.large)
            }
        }
        .frame(maxWidth: .infinity)
    }

    private func save() {
        let dialog = NSSavePanel()
        dialog.nameFieldStringValue = (setup.filename as NSString).lastPathComponent
        dialog.allowedContentTypes = [UTType(filenameExtension: "conf") ?? .plainText]
        guard dialog.runModal() == .OK, let url = dialog.url else { return }
        do {
            // Readable only by you, and complete or not there at all.
            let file = try StagedDownload(destination: url)
            do {
                try Data(setup.config.utf8).write(to: file.temporary)
                try file.commit()
            } catch {
                file.discard()
                throw error
            }
            message = "Gesichert."
        } catch {
            message = "Die Datei konnte nicht gespeichert werden."
        }
    }

    private func copy() {
        let board = NSPasteboard.general
        // The key stays on this Mac, and clipboard histories are asked to skip it.
        board.prepareForNewContents(with: .currentHostOnly)
        board.setString(setup.config, forType: .string)
        board.setData(Data(), forType: NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType"))
        message = "Kopiert. Er bleibt in der Zwischenablage, bis du etwas anderes kopierst."
    }
}
