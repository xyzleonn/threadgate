import SwiftUI

struct SettingsView: View {
    @Bindable var model: Model

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text("Einstellungen").font(.title2.weight(.semibold)).foregroundStyle(Theme.text).accessibilityAddTraits(.isHeader)
                row("circle.lefthalf.filled", "Erscheinungsbild", "Gilt für Fenster, Menü und Panel.") {
                    Picker("Erscheinungsbild", selection: $model.appearance) {
                        ForEach(Appearance.allCases) { Text($0.label).tag($0) }
                    }
                    .labelsHidden()
                    .frame(width: 180)
                }
                row("power", "Beim Anmelden starten", model.launchError ?? "Threadgate startet in der Menüleiste.") {
                    Toggle("Beim Anmelden starten", isOn: Binding(get: { model.launchAtLogin }, set: model.setLaunchAtLogin))
                        .toggleStyle(.switch)
                        .labelsHidden()
                }
                row("keyboard", "Tastenkürzel", model.shortcutAvailable ? "Verbindet und trennt von überall." : "Nicht verfügbar. Prüfe, ob das Kürzel bereits belegt ist.") {
                    Text("⌃⌥V").font(.title3).foregroundStyle(Theme.text)
                }
                row("network", "Tunnel", "Name des Tunnels in der WireGuard-App.") {
                    Text(model.name).multilineTextAlignment(.trailing).frame(maxWidth: 180, alignment: .trailing).foregroundStyle(Theme.text).textSelection(.enabled)
                }
            }
            .onAppear { model.refreshLoginStatus() }
            .padding(.vertical, 12)
            .frame(maxWidth: 680, alignment: .leading)
            .padding(.horizontal, 24)
            .frame(maxWidth: .infinity)
        }
    }

    private func row(_ icon: String, _ title: String, _ detail: String, @ViewBuilder control: () -> some View) -> some View {
        HStack(spacing: 12) {
            RowIcon(name: icon)
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.headline).foregroundStyle(Theme.text)
                Text(detail).font(.callout).foregroundStyle(Theme.secondary).fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            control()
        }
        .padding(16)
        .card()
    }
}
