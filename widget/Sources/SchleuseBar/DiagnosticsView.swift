import SchleuseCore
import SwiftUI

struct DiagnosticsView: View {
    let model: Model
    @State private var request = 0
    @State private var checking = false
    @State private var result: Report?

    private struct Report {
        let tunnel: TunnelState
        let route: Bool?
        let latency: Int?
        let firewall: Bool?
        let date = Date()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let result {
                Text(result.date, format: .dateTime.hour().minute().second())
                    .monospacedDigit()
                row("Tunnel laut macOS", tunnelLabel(result.tunnel))
                row("Pfad zum Panel", result.route.map { $0 ? "Über VPN" : "Unbestätigt" } ?? "Nicht geprüft")
                row("Antwort vom Server", responseLabel(result))
                row("Kill Switch", firewallLabel(result))
            }
            Button {
                checking = true
                result = nil
                request += 1
            } label: {
                Label(checking ? "Prüfe …" : "Verbindung prüfen", systemImage: "stethoscope")
            }
            .buttonStyle(.glass)
            .disabled(checking)
        }
        .font(.callout)
        .foregroundStyle(Theme.text)
        .task(id: request) {
            guard checking else { return }
            defer { checking = false }
            let vpn = SystemVPN(name: model.name)
            let (state, route) = await Task.detached {
                let (state, sample) = vpn.snapshot()
                return (state, state == .connected ? sample?.routesToPanel ?? false : nil)
            }.value
            guard !Task.isCancelled else { return }
            let latency = route == true ? await probeServer() : nil
            let firewall = model.killInstalled ? await model.firewall.active() : nil
            guard !Task.isCancelled else { return }
            result = Report(tunnel: state, route: route, latency: latency, firewall: firewall)
        }
    }

    private func row(_ title: String, _ value: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(title).foregroundStyle(Theme.secondary)
            Spacer()
            Text(value).multilineTextAlignment(.trailing)
        }
        .accessibilityElement(children: .combine)
    }

    private func tunnelLabel(_ state: TunnelState) -> String {
        switch state {
        case .connected: "Aktiv"
        case .disconnected: "Getrennt"
        case .connecting: "Wird verbunden"
        case .disconnecting: "Wird getrennt"
        case .missing: "Nicht gefunden"
        }
    }

    private func responseLabel(_ report: Report) -> String {
        if let latency = report.latency { return "Bestätigt, \(latency) ms" }
        return report.route == true ? "Unbestätigt" : "Nicht geprüft"
    }

    private func firewallLabel(_ report: Report) -> String {
        if let firewall = report.firewall { return firewall ? "Aktiv" : "Aus" }
        return model.killInstalled ? "Unbekannt" : "Nicht installiert"
    }
}
