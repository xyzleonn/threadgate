import SwiftUI

enum Tab: Int, CaseIterable, Identifiable {
    case connection, overview, devices, server, settings
    var id: Int { rawValue }

    var label: String {
        switch self {
        case .connection: "Verbindung"
        case .overview: "Übersicht"
        case .devices: "Geräte"
        case .server: "Server"
        case .settings: "Einstellungen"
        }
    }
    var icon: String {
        switch self {
        case .connection: "power"
        case .overview: "chart.xyaxis.line"
        case .devices: "laptopcomputer.and.iphone"
        case .server: "server.rack"
        case .settings: "gearshape"
        }
    }
    /// The page of the web panel this tab shows, if it is one.
    var route: String? {
        switch self {
        case .overview: "#/"
        case .devices: "#/geraete"
        case .server: "#/einstellungen"
        default: nil
        }
    }
}

struct MainWindow: View {
    let model: Model
    @State private var tab = Tab.connection
    @Namespace private var selection
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        VStack(spacing: 12) {
            brand
            tabs
            content
        }
        .background(Backdrop())
        .frame(minWidth: 720, minHeight: 760)
        .tint(Theme.accent)
    }

    @ViewBuilder private var content: some View {
        if let route = tab.route {
            PanelPage(model: model, route: route).frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if tab == .settings {
            SettingsView(model: model)
        } else {
            ConnectionView(model: model)
        }
    }

    /// The traffic lights are native; this is the other end of the title bar.
    private var brand: some View {
        HStack(spacing: 8) {
            Spacer()
            Image(systemName: "lock.shield.fill")
                .foregroundStyle(.white)
                .frame(width: 26, height: 26)
                .background(Theme.accent, in: .rect(cornerRadius: 7))
                .accessibilityHidden(true)
            Text("Schleuse").font(.headline).foregroundStyle(Theme.text)
        }
        .padding(.horizontal, 20)
        .padding(.top, 10)
    }

    private var tabs: some View {
        HStack(spacing: 6) {
            ForEach(Tab.allCases) { item in
                Button {
                    withAnimation(reduceMotion ? nil : .spring(duration: 0.3, bounce: 0.2)) { tab = item }
                } label: {
                    VStack(spacing: 4) {
                        Image(systemName: item.icon).font(.system(size: 17))
                        Text(item.label).font(.caption.weight(tab == item ? .semibold : .medium))
                    }
                    .foregroundStyle(tab == item ? Theme.accentText : Theme.secondary)
                    .frame(maxWidth: .infinity, minHeight: 52)
                    .background {
                        if tab == item {
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .fill(Theme.solid.opacity(0.85))
                                .shadow(color: .black.opacity(0.08), radius: 6, y: 3)
                                .matchedGeometryEffect(id: "tab", in: selection)
                        }
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .keyboardShortcut(KeyEquivalent(Character("\(item.rawValue + 1)")))
                .accessibilityAddTraits(tab == item ? .isSelected : [])
            }
        }
        .padding(6)
        .card(radius: 18)
        .padding(.horizontal, 40)
    }
}
