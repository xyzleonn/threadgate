import SchleuseCore
import SwiftUI

struct HistoryView: View {
    let history: ConnectionHistory

    var body: some View {
        DisclosureGroup("Verbindungsverlauf") {
            VStack(alignment: .leading, spacing: 10) {
                Text("Bis zu 30 Ereignisse seit dem Start der App.")
                    .foregroundStyle(Theme.secondary)
                if history.entries.isEmpty {
                    Text("Noch keine Ereignisse.")
                }
                ForEach(history.entries) { entry in
                    HStack(alignment: .firstTextBaseline, spacing: 12) {
                        Text(entry.date, format: .dateTime.day().month().hour().minute().second())
                            .monospacedDigit()
                            .foregroundStyle(Theme.secondary)
                        Text(label(entry.event))
                    }
                    .accessibilityElement(children: .combine)
                }
            }
            .font(.callout)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.top, 12)
        }
        .padding(16)
        .foregroundStyle(Theme.text)
        .card()
    }

    private func label(_ event: ConnectionHistory.Event) -> String {
        switch event {
        case .sleep: "Ruhezustand"
        case .wake: "Mac aufgeweckt"
        case .networkChanged: "Netzwerk geändert"
        case .status(.connected, true): "VPN bestätigt"
        case .status(.connected, false): "VPN unbestätigt"
        case .status(.connecting, _): "VPN wird verbunden"
        case .status(.disconnecting, _): "VPN wird getrennt"
        case .status(.disconnected, _): "VPN getrennt"
        case .status(.missing, _): "Tunnel nicht gefunden"
        }
    }
}
