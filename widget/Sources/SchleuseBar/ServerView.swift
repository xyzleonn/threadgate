import AppKit
import SchleuseCore
import SwiftUI

/// The server's own settings: network, password, sessions and backup.
struct ServerView: View {
    let model: Model
    let panel: PanelModel

    var body: some View {
        PanelGate(model: model, panel: panel) { ServerForm(panel: panel) }
    }
}

private struct ServerForm: View {
    @Environment(\.hideSensitive) private var hideSensitive
    let panel: PanelModel
    @State private var settings: PanelSettings?
    @State private var endpoint = ""
    @State private var dns = ""
    @State private var mtu = ""
    @State private var network = Outcome()
    @State private var current = ""
    @State private var new = ""
    @State private var repeated = ""
    @State private var password = Outcome()
    @State private var session = Outcome()
    @State private var backup = Outcome()
    @State private var confirmAll = false
    @State private var busy = false

    /// What happened to the last action of one card.
    private struct Outcome {
        var text: String?
        var failed = false
    }

    var body: some View {
        ScrollView {
            VStack(spacing: 12) {
                Text("Server").font(.system(size: 26, weight: .semibold, design: .rounded))
                    .foregroundStyle(Theme.text)
                    .accessibilityAddTraits(.isHeader)
                    .frame(maxWidth: .infinity, alignment: .leading)
                networkCard
                passwordCard
                sessionCard
                backupCard
            }
            .padding(.vertical, 12)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 24)
        }
        .defaultScrollAnchor(.top)
        .task { await load() }
        .confirmationDialog("Alle Sitzungen beenden?", isPresented: $confirmAll) {
            Button("Überall abmelden", role: .destructive) { logout(everywhere: true) }
        } message: {
            Text("Du wirst überall abgemeldet, auch hier.")
        }
    }

    private var networkCard: some View {
        card("Netz", network) {
            if settings == nil {
                if network.failed {
                    Button("Erneut versuchen") { Task { await load() } }
                } else {
                    ProgressView().controlSize(.small)
                }
            } else {
                field("Server-Adresse", "IP oder Name mit Port, z. B. vpn.example.com:51820", text: $endpoint, secret: hideSensitive)
                field("DNS-Server", "Mehrere mit Komma trennen", text: $dns, secret: hideSensitive)
                field("MTU", "Leer lassen, dann entscheidet das Gerät", text: $mtu)
                Text("Änderungen gelten für neu erzeugte Konfigurationen.")
                    .font(.callout).foregroundStyle(Theme.secondary)
                Button("Netz speichern", action: saveNetwork).disabled(busy)
            }
        }
    }

    private var passwordCard: some View {
        card("Passwort", password) {
            secure("Aktuelles Passwort", text: $current)
            secure("Neues Passwort (mindestens 12 Zeichen)", text: $new)
            secure("Neues Passwort wiederholen", text: $repeated)
            Button("Passwort ändern", action: changePassword)
                .disabled(busy || current.isEmpty || new.isEmpty || repeated.isEmpty)
        }
    }

    private var sessionCard: some View {
        card("Sitzung", session) {
            HStack {
                Button("Abmelden") { logout(everywhere: false) }
                Button(role: .destructive) { confirmAll = true } label: {
                    Text("Alle Sitzungen beenden …").foregroundStyle(Theme.danger)
                }
            }
            .disabled(busy)
        }
    }

    private var backupCard: some View {
        card("Backup und Version", backup) {
            Text("Das Backup enthält deine Geräte und Einstellungen, aber keine privaten Schlüssel der Geräte. Bewahre es trotzdem sicher auf.")
                .font(.callout).foregroundStyle(Theme.secondary)
                .fixedSize(horizontal: false, vertical: true)
            Button("Backup sichern …", systemImage: "square.and.arrow.down", action: saveBackup).disabled(busy)
            if let settings {
                Text("Threadgate \(settings.version), Netz \(masked(settings.network.ipv4, hidden: hideSensitive)) und \(masked(settings.network.ipv6, hidden: hideSensitive))")
                    .font(.callout).foregroundStyle(Theme.secondary)
                    .textSelection(.enabled)
            }
        }
    }

    private func card(_ title: String, _ outcome: Outcome, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title).font(.headline).foregroundStyle(Theme.text).accessibilityAddTraits(.isHeader)
            content()
            if let text = outcome.text {
                Text(text).font(.callout).foregroundStyle(outcome.failed ? Theme.danger : Theme.success)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .controlSize(.large)
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }

    private func field(_ label: String, _ hint: String, text: Binding<String>, secret: Bool = false) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(label).font(.callout.weight(.medium)).foregroundStyle(Theme.text).accessibilityHidden(true)
            Group {
                // A secure field stays editable and shows dots.
                if secret {
                    SecureField(label, text: text, prompt: Text(""))
                } else {
                    TextField(label, text: text, prompt: Text(""))
                }
            }
            .textFieldStyle(.roundedBorder).labelsHidden().autocorrectionDisabled()
            Text(hint).font(.caption).foregroundStyle(Theme.secondary)
        }
        .frame(maxWidth: 360, alignment: .leading)
    }

    private func secure(_ label: String, text: Binding<String>) -> some View {
        SecureField(label, text: text, prompt: Text(label))
            .textFieldStyle(.roundedBorder)
            .labelsHidden()
            .frame(maxWidth: 360)
    }

    private func use(_ loaded: PanelSettings) {
        settings = loaded
        endpoint = loaded.endpoint
        dns = loaded.dns.joined(separator: ", ")
        mtu = loaded.mtu == 0 ? "" : String(loaded.mtu)
    }

    private func load() async {
        network = Outcome()
        do throws(PanelError) {
            use(try await panel.perform { client, cookie throws(PanelError) in
                try await client.get("settings", cookie: cookie) as PanelSettings
            })
        } catch {
            network = Outcome(text: error.message, failed: true)
        }
    }

    private func run(_ outcome: Binding<Outcome>, _ work: @escaping @MainActor () async throws(PanelError) -> String?) {
        guard !busy else { return }
        busy = true
        outcome.wrappedValue = Outcome()
        Task {
            defer { busy = false }
            do throws(PanelError) {
                outcome.wrappedValue = Outcome(text: try await work())
            } catch {
                outcome.wrappedValue = Outcome(text: error.message, failed: true)
            }
        }
    }

    private func saveNetwork() {
        let typed = mtu.trimmingCharacters(in: .whitespaces)
        guard let size = typed.isEmpty ? 0 : Int(typed) else {
            network = Outcome(text: "Die MTU ist eine Zahl.", failed: true)
            return
        }
        let endpoint = endpoint.trimmingCharacters(in: .whitespaces), servers = splitList(dns)
        run($network) { () throws(PanelError) in
            use(try await panel.perform { client, cookie throws(PanelError) in
                try await client.saveNetwork(endpoint: endpoint, dns: servers, mtu: size, cookie: cookie)
            })
            panel.forgetEndpoint()
            return "Gespeichert."
        }
    }

    private func changePassword() {
        guard new == repeated else {
            password = Outcome(text: "Die neuen Passwörter sind nicht gleich.", failed: true)
            return
        }
        let old = current, fresh = new
        run($password) { () throws(PanelError) in
            try await panel.perform { client, cookie throws(PanelError) in
                try await client.changePassword(current: old, new: fresh, cookie: cookie)
            }
            current = ""
            new = ""
            repeated = ""
            return "Passwort geändert."
        }
    }

    private func logout(everywhere: Bool) {
        run($session) { () throws(PanelError) in
            // The refresh after it finds the session gone and shows the login.
            try await panel.perform { client, cookie throws(PanelError) in
                try await client.logout(everywhere: everywhere, cookie: cookie)
            }
            return nil
        }
    }

    private func saveBackup() {
        run($backup) { () throws(PanelError) in
            let file = try await panel.perform { client, cookie throws(PanelError) in
                try await client.backup(cookie: cookie)
            }
            let dialog = NSSavePanel()
            dialog.nameFieldStringValue = file.filename
            guard dialog.runModal() == .OK, let url = dialog.url else { return nil }
            do {
                // Readable only by you; an old file stays until the new one is complete.
                let staged = try StagedDownload(destination: url)
                do {
                    try file.data.write(to: staged.temporary)
                    try staged.commit()
                } catch {
                    staged.discard()
                    throw error
                }
            } catch {
                throw PanelError.server("Die Datei konnte nicht gespeichert werden.")
            }
            return "Gesichert."
        }
    }
}
