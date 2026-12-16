import AppKit
import SchleuseCore
import SwiftUI

struct DevicesView: View {
    private enum Sheet: Identifiable {
        case add
        case edit(PanelDevice)
        var id: String {
            switch self {
            case .add: "add"
            case .edit(let device): device.id
            }
        }
    }

    let model: Model
    let panel: PanelModel
    let openServerSettings: () -> Void
    @State private var sheet: Sheet?

    var body: some View {
        // The sheet sits outside the gate: a short loss of the connection must
        // not throw away a QR code that is shown only once.
        PanelGate(model: model, panel: panel) { page }
            .sheet(item: $sheet) { sheet in
                switch sheet {
                case .add: AddDeviceSheet(panel: panel)
                case .edit(let device): DeviceSheet(panel: panel, device: device)
                }
            }
    }

    private var canAdd: Bool { panel.live && panel.status?.endpointConfigured == true }

    private var page: some View {
        ScrollView {
            VStack(spacing: 12) {
                HStack {
                    Text("Geräte").font(.system(size: 26, weight: .semibold, design: .rounded))
                        .foregroundStyle(Theme.text)
                        .accessibilityAddTraits(.isHeader)
                    Spacer()
                    Button("Gerät hinzufügen", systemImage: "plus") { sheet = .add }
                        .buttonStyle(.glassProminent)
                        .controlSize(.large)
                        .disabled(!canAdd)
                        .keyboardShortcut("n")
                        .help("Gerät hinzufügen  ⌘N")
                }
                if panel.status?.endpointConfigured == false {
                    note("Die Server-Adresse fehlt", "Trag sie in den Server-Einstellungen ein, dann kannst du Geräte hinzufügen.") {
                        Button("Zu den Einstellungen", action: openServerSettings).buttonStyle(SoftButton())
                    }
                }
                if !panel.live {
                    note("Keine Verbindung zu Threadgate", "Die Liste ist nicht aktuell. Prüfe, ob dein VPN verbunden ist.") {
                        EmptyView()
                    }
                }
                list
            }
            .padding(.vertical, 12)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 24)
        }
        .defaultScrollAnchor(.top)
    }

    @ViewBuilder private var list: some View {
        if panel.status == nil {
            ProgressView("Geräte werden geladen").frame(maxWidth: .infinity, minHeight: 160)
        } else if panel.devices.isEmpty {
            ContentUnavailableView(
                "Noch keine Geräte", systemImage: "laptopcomputer.and.iphone",
                description: Text("Füge dein erstes Gerät hinzu. Du bekommst einen QR-Code, den du mit der WireGuard-App scannst."))
                .card()
        } else {
            VStack(spacing: 0) {
                ForEach(panel.devices) { device in
                    if device.id != panel.devices.first?.id { Divider().padding(.horizontal, 16) }
                    DeviceRow(
                        device: device,
                        edit: device.managed ? { sheet = .edit(device) } : nil,
                        reservesButton: true)
                }
            }
            .card()
        }
    }

    private func note(_ title: String, _ text: String, @ViewBuilder action: () -> some View) -> some View {
        HStack(spacing: 12) {
            RowIcon(name: "exclamationmark.triangle", color: Theme.warning)
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.headline).foregroundStyle(Theme.text)
                Text(text).font(.callout).foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            action()
        }
        .padding(16)
        .card()
    }
}
