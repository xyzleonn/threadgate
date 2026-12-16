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
        Window("Schleuse", id: "main") {
            MainWindow(model: model)
                // In the Dock while the window is open, only in the menu bar otherwise.
                .onAppear { NSApp.setActivationPolicy(.regular) }
                .onDisappear { NSApp.setActivationPolicy(.accessory) }
        }
        .windowStyle(.hiddenTitleBar)
        .defaultSize(width: 820, height: 880)
        .restorationBehavior(.disabled)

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
        NSApp.appearance = Model.shared.appearance.nsAppearance
        // Started at login: stay in the menu bar.
        let event = NSAppleEventManager.shared().currentAppleEvent
        if event?.paramDescriptor(forKeyword: keyAEPropData)?.enumCodeValue == keyAELaunchedAsLogInItem {
            DispatchQueue.main.async { NSApp.windows.first { $0.identifier?.rawValue == "main" }?.close() }
        } else {
            NSApp.setActivationPolicy(.regular)
            NSApp.activate()
        }
    }

    // Quitting must not leave the Mac cut off with no switch to reach.
    func applicationWillTerminate(_: Notification) {
        KillSwitch().run(.off)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool { false }
}
