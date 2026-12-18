import SwiftUI

struct SettingsView: View {
    @Bindable var model: Model

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text("Einstellungen").font(.title2.weight(.semibold)).foregroundStyle(Theme.text).accessibilityAddTraits(.isHeader)
                row("circle.lefthalf.filled", "Erscheinungsbild", "Gilt für Fenster und Menü.") {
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
                row("menubar.rectangle", "Menüleiste", "Zusatzwert bei bestätigtem VPN. Die Datenrate zählt Upload und Download zusammen.") {
                    Picker("Menüleiste", selection: $model.menuDisplay) {
                        ForEach(MenuDisplay.allCases) { Text($0.title).tag($0) }
                    }
                    .labelsHidden()
                    .frame(width: 180)
                }
                row("bell", "VPN-Meldungen", model.notificationError ?? "Meldet längere Unterbrechungen und die Rückkehr des VPN.") {
                    Toggle("VPN-Meldungen", isOn: Binding(get: { model.notificationsEnabled }, set: model.setNotifications))
                        .toggleStyle(.switch)
                        .labelsHidden()
                        .disabled(model.requestingNotifications)
                }
                row("waveform.path", "Glasfaden", "Bei Datenverkehr gleitet ein Schimmer durch die Linie im Menü.") {
                    Toggle("Glasfaden", isOn: $model.trafficThread)
                        .toggleStyle(.switch)
                        .labelsHidden()
                }
                row("speaker.wave.1", "Verbindungston", "Spielt einen kurzen Ton, sobald der Server durch den VPN antwortet.") {
                    Toggle("Verbindungston", isOn: $model.connectionSound)
                        .toggleStyle(.switch)
                        .labelsHidden()
                }
                row("keyboard", "Tastenkürzel", model.shortcutAvailable ? "Verbindet und trennt von überall." : "Nicht verfügbar. Prüfe, ob das Kürzel bereits belegt ist.") {
                    Text("⌃⌥V").font(.title3).foregroundStyle(Theme.text)
                }
                row("eye.slash", "Sensible Daten ausblenden", "Zeigt Server-Adresse, IPs und DNS als Punkte, etwa für Screenshots oder beim Teilen des Bildschirms.") {
                    Toggle("Sensible Daten ausblenden", isOn: $model.hideSensitive)
                        .toggleStyle(.switch)
                        .labelsHidden()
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
