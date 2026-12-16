import SchleuseCore
import SwiftUI

struct DiagnosticsView: View {
    let model: Model
    var inMenu = false
    @State private var request = 0
    @State private var checking = false
    @State private var result: Report?

    private struct Report {
        let tunnel: TunnelState
        let route: Bool?
        let latency: Int?
        let firewall: Bool?
        let dns: LeakResult
        let ipv6: LeakResult
        let blocker: Bool?
        let date = Date()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let result {
                Text(result.date, format: .dateTime.hour().minute().second())
                    .monospacedDigit()
                    .foregroundStyle(Theme.secondary)
                    .padding(.horizontal, inMenu ? 8 : 0)
                row("Tunnel laut macOS", tunnelLabel(result.tunnel))
                row("Pfad zum Panel", result.route.map { $0 ? "Über VPN" : "Unbestätigt" } ?? "Nicht geprüft")
                row("Antwort vom Server", responseLabel(result))
                row("DNS", leakLabel(result.dns))
                row("IPv6", leakLabel(result.ipv6))
                row("Tracker-Blocker", result.blocker.map { $0 ? "Aktiv" : "Nicht aktiv" } ?? "Nicht geprüft")
                row("Kill Switch", firewallLabel(result))
            }
            if inMenu {
                button.buttonStyle(MenuRow())
            } else {
                button.buttonStyle(SoftButton())
            }
        }
        .font(.callout)
        .foregroundStyle(Theme.text)
        .task(id: request) {
            guard checking else { return }
            defer { checking = false }
            let vpn = SystemVPN(name: model.name)
            let (state, route, dns, ipv6, blocker) = await Task.detached {
                let (state, sample) = vpn.snapshot()
                let connected = state == .connected
                let dns = connected ? checkDNS() : .unknown
                // Without its own resolver the answer would say nothing.
                return (state, connected ? sample?.routesToPanel ?? false : nil,
                        dns, connected ? checkIPv6(tunnel: sample?.interface) : .unknown,
                        dns == .throughTunnel ? blockerAnswers() : nil)
            }.value
            guard !Task.isCancelled else { return }
            let latency = route == true ? await probeServer() : nil
            let firewall = model.killInstalled ? await model.firewall.active() : nil
            guard !Task.isCancelled else { return }
            result = Report(tunnel: state, route: route, latency: latency, firewall: firewall,
                            dns: dns, ipv6: ipv6, blocker: blocker)
        }
    }

    private var button: some View {
        Button {
            checking = true
            result = nil
            request += 1
        } label: {
            let title = checking ? "Prüfe …" : "Verbindung prüfen"
            if inMenu {
                MenuLabel(title: title, icon: "stethoscope")
            } else {
                Label(title, systemImage: "stethoscope")
            }
        }
        .disabled(checking)
    }

    private func row(_ title: String, _ value: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(title).foregroundStyle(Theme.secondary)
            Spacer()
            Text(value).multilineTextAlignment(.trailing)
        }
        .padding(.horizontal, inMenu ? 8 : 0)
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

    private func leakLabel(_ result: LeakResult) -> String {
        switch result {
        case .throughTunnel: "Über VPN"
        case .outside: "Am VPN vorbei"
        case .noRoute: "Kein Weg nach außen"
        case .unknown: "Nicht geprüft"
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
