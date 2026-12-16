import AppKit
import SchleuseCore
import SwiftUI

private let violet = Color(
    nsColor: NSColor(name: nil) { look in
        look.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
            ? NSColor(red: 0.67, green: 0.59, blue: 1, alpha: 1)
            : NSColor(red: 0.35, green: 0.25, blue: 0.87, alpha: 1)
    })

struct PanelView: View {
    @Bindable var model: Model

    private var title: String {
        switch model.state {
        case .connected: "Verbunden"
        case .connecting: "Verbinde …"
        case .disconnecting: "Trenne …"
        case .disconnected: "Getrennt"
        case .missing: "Kein Tunnel"
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            header
            if model.state == .missing {
                Text("In der WireGuard-App gibt es keinen Tunnel „\(model.name)“.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            } else {
                rates
                connectButton
            }
            Divider()
            footer
        }
        .padding(16)
        .frame(width: 280)
        .tint(violet)
        .animation(.spring(duration: 0.35, bounce: 0.15), value: model.state)
    }

    private var header: some View {
        HStack(alignment: .firstTextBaseline) {
            Text(title).font(.title3.weight(.semibold))
            Spacer()
            if let since = model.since {
                TimelineView(.periodic(from: since, by: 1)) { context in
                    Text(formatDuration(context.date.timeIntervalSince(since)))
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                        .help("Seit die App den Tunnel verbunden sieht")
                }
            }
        }
    }

    private var rates: some View {
        HStack(spacing: 8) {
            rate("Download", "arrow.down", model.rates.down)
            rate("Upload", "arrow.up", model.rates.up)
        }
    }

    private func rate(_ label: String, _ icon: String, _ value: Double) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Label(label, systemImage: icon).font(.caption).foregroundStyle(.secondary)
            Text(model.isUp ? formatRate(value) : "–")
                .font(.title2.weight(.light))
                .monospacedDigit()
                .contentTransition(.numericText())
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(10)
        .glassEffect(.regular, in: .rect(cornerRadius: 14))
    }

    private var connectButton: some View {
        Button(action: model.toggle) {
            Text(model.isUp ? "Trennen" : "Verbinden").frame(maxWidth: .infinity)
        }
        .controlSize(.extraLarge)
        .buttonStyle(.glassProminent)
        .disabled(model.state == .connecting || model.state == .disconnecting)
        .help("Tastenkürzel: ⌃⌥V")
    }

    private var footer: some View {
        VStack(alignment: .leading, spacing: 8) {
            Toggle("Beim Anmelden starten", isOn: $model.launchAtLogin).toggleStyle(.checkbox)
            if let error = model.launchError {
                Text(error).font(.caption).foregroundStyle(.red)
            }
            HStack {
                Button("Panel öffnen") {
                    NSWorkspace.shared.open(URL(string: "http://10.66.0.1:8787")!)
                }
                .disabled(!model.isUp)
                Spacer()
                Button("Beenden") { NSApp.terminate(nil) }
            }
            .buttonStyle(.glass)
        }
    }
}
