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
        case .server: "#/einstellungen"
        default: nil
        }
    }
}

struct MainWindow: View {
    let model: Model
    @State private var tab = Tab.connection
    @State private var panel = PanelModel()
    @Namespace private var selection
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        VStack(spacing: 12) {
            brand
            tabs
            content
        }
        .background(Backdrop())
        .frame(minWidth: 580, minHeight: 580)
        .tint(Theme.accent)
    }

    @ViewBuilder private var content: some View {
        if let route = tab.route {
            PanelPage(model: model, route: route).frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if tab == .settings {
            SettingsView(model: model)
        } else if tab == .overview {
            OverviewView(model: model, overview: panel) { tab = .devices }
        } else if tab == .devices {
            DevicesView(model: model, panel: panel) { tab = .server }
        } else {
            ConnectionView(model: model)
        }
    }

    /// The traffic lights are native; this is the other end of the title bar.
    private var brand: some View {
        HStack(spacing: 8) {
            Image(nsImage: NSApp.applicationIconImage)
                .resizable()
                .frame(width: 32, height: 32)
                .accessibilityHidden(true)
            Text("Threadgate").font(.headline).foregroundStyle(Theme.text)
        }
        .padding(.horizontal, 20)
        .padding(.top, 8)
    }

    private var tabs: some View {
        HStack(spacing: 2) {
            ForEach(Tab.allCases) { item in
                Button {
                    withAnimation(reduceMotion ? nil : .smooth(duration: 0.22)) { tab = item }
                } label: {
                    VStack(spacing: 3) {
                        Image(systemName: item.icon).font(.system(size: 17))
                        Text(item.label).font(.callout.weight(.medium)).lineLimit(1).minimumScaleFactor(0.85)
                    }
                    .foregroundStyle(tab == item ? Theme.accentText : Theme.secondary)
                    .frame(maxWidth: .infinity, minHeight: 48)
                    .background {
                        if tab == item {
                            Capsule()
                                .fill(Theme.accent.opacity(0.14))
                                .matchedGeometryEffect(id: "tab", in: selection)
                        }
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(ControlFeedback())
                .help("\(item.label)  ⌘\(item.rawValue + 1)")
                .keyboardShortcut(KeyEquivalent(Character("\(item.rawValue + 1)")))
                .accessibilityAddTraits(tab == item ? .isSelected : [])
            }
        }
        .padding(5)
        .background(Theme.glass, in: Capsule())
        .glassEffect(.regular, in: .capsule)
        .frame(maxWidth: 680)
        .padding(.horizontal, 24)
    }
}
