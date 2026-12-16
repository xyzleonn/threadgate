import AppKit
import SchleuseCore
import SwiftUI

@main
struct SchleuseBarApp: App {
    @NSApplicationDelegateAdaptor private var delegate: Delegate
    private var model = Model.shared

    init() {
        // `Schleuse --status` prints what the menu would show, then quits.
        if CommandLine.arguments.contains("--status") {
            let vpn = SystemVPN(name: Model.shared.name)
            print("Tunnel \(vpn.name): \(vpn.state())")
            if let c = tunnelCounters() {
                print("Empfangen \(c.down) B, gesendet \(c.up) B")
            } else {
                print("Kein Tunnel-Interface gefunden")
            }
            exit(0)
        }
    }

    var body: some Scene {
        MenuBarExtra {
            PanelView(model: model)
        } label: {
            Image(systemName: model.isUp ? "lock.shield.fill" : "lock.open")
                .accessibilityLabel(model.isUp ? "Schleuse verbunden" : "Schleuse getrennt")
        }
        .menuBarExtraStyle(.window)
    }
}

final class Delegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_: Notification) {
        HotKey.register()
    }
}
