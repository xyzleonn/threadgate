import SwiftUI

struct SettingsView: View {
    @Bindable var model: Model

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text("Einstellungen").font(.title2.weight(.semibold)).foregroundStyle(Theme.text)
                row("Erscheinungsbild", "Gilt für Fenster, Menü und Panel.") {
                    Picker("Erscheinungsbild", selection: $model.appearance) {
                        ForEach(Appearance.allCases) { Text($0.label).tag($0) }
                    }
                    .labelsHidden()
                    .frame(width: 180)
                }
                row("Beim Anmelden starten", model.launchError ?? "Schleuse startet in der Menüleiste.") {
                    Toggle("Beim Anmelden starten", isOn: Binding(get: { model.launchAtLogin }, set: model.setLaunchAtLogin))
                        .toggleStyle(.switch)
                        .labelsHidden()
                }
                row("Tastenkürzel", model.shortcutAvailable ? "Verbindet und trennt von überall." : "Nicht verfügbar. Prüfe, ob das Kürzel bereits belegt ist.") {
                    Text("⌃⌥V").font(.title3).foregroundStyle(Theme.text)
                }
                row("Tunnel", "Name des Tunnels in der WireGuard-App.") {
                    Text(model.name).foregroundStyle(Theme.text).textSelection(.enabled)
                }
            }
            .onAppear { model.refreshLoginStatus() }
            .padding(.horizontal, 40)
            .padding(.vertical, 8)
            .frame(maxWidth: 760, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
    }

    private func row(_ title: String, _ detail: String, @ViewBuilder control: () -> some View) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.headline).foregroundStyle(Theme.text)
                Text(detail).font(.callout).foregroundStyle(Theme.secondary)
            }
            Spacer()
            control()
        }
        .padding(16)
        .card()
    }
}
