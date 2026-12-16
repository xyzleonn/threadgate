import AppKit
import Network
import SchleuseCore
import SwiftUI
import UserNotifications

@main
struct SchleuseBarApp: App {
    @NSApplicationDelegateAdaptor private var delegate: Delegate
    private var model = Model.shared

    init() {
        // `Schleuse --status` prints what the menu would show, then quits.
        if CommandLine.arguments.contains("--status") {
            let vpn = SystemVPN(name: Model.shared.name)
            print("Tunnel \(vpn.name): \(vpn.state())")
            if let c = vpn.snapshot().1?.counters {
                print("Empfangen \(c.down) B, gesendet \(c.up) B")
            } else {
                print("Kein Tunnel-Interface gefunden")
            }
            exit(0)
        }
    }

    var body: some Scene {
        Window("Threadgate", id: "main") {
            MainWindow(model: model)
                // In the Dock while the window is open, only in the menu bar otherwise.
                .onAppear { NSApp.setActivationPolicy(.regular) }
                .onDisappear { NSApp.setActivationPolicy(.accessory) }
        }
        .windowStyle(.hiddenTitleBar)
        .defaultSize(width: 760, height: 800)
        .restorationBehavior(.disabled)

        MenuBarExtra {
            PanelView(model: model)
        } label: {
            HStack(spacing: 4) {
                Image(nsImage: model.phase.menuMark.image)
                if let metric = model.menuMetric {
                    Text(metric).monospacedDigit()
                }
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Threadgate, \(PhaseStyle(model.phase).title)")
            .accessibilityValue(model.menuMetric ?? "")
        }
        .menuBarExtraStyle(.window)
    }
}

@MainActor
final class Delegate: NSObject, NSApplicationDelegate, UNUserNotificationCenterDelegate {
    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        [.banner, .list]
    }

    private let monitor = NWPathMonitor()
    private static var quitRequested = false

    /// The only way out: ⌘Q and the Dock leave the app in the menu bar.
    static func quit() {
        quitRequested = true
        NSApp.terminate(nil)
    }

    @objc private func sleeping() { Model.shared.networkChanged(sleeping: true) }
    @objc private func waking() { Model.shared.networkChanged(sleeping: false) }

    func applicationDidBecomeActive(_: Notification) { Model.shared.refreshLoginStatus() }

    func applicationDidFinishLaunching(_: Notification) {
        UNUserNotificationCenter.current().delegate = self
        Model.shared.shortcutAvailable = HotKey.register()
        let center = NSWorkspace.shared.notificationCenter
        center.addObserver(self, selector: #selector(sleeping), name: NSWorkspace.willSleepNotification, object: nil)
        center.addObserver(self, selector: #selector(waking), name: NSWorkspace.didWakeNotification, object: nil)
        monitor.pathUpdateHandler = { _ in
            Task { @MainActor in Model.shared.networkChanged() }
        }
        monitor.start(queue: .main)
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

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        // Logout, restart and shutdown say why they quit; never hold those up.
        let event = NSAppleEventManager.shared().currentAppleEvent
        let system = event?.attributeDescriptor(forKeyword: AEKeyword(kAEQuitReason)) != nil
        guard Self.quitRequested || system else {
            // A sheet may hold a device key that is shown only once: keep it.
            let window = sender.windows.first { $0.identifier?.rawValue == "main" }
            if window?.attachedSheet == nil { window?.close() }
            return .terminateCancel
        }
        let model = Model.shared
        guard model.killInstalled || model.killActive else { return .terminateNow }
        guard !model.quitting else { return .terminateLater }
        model.quitting = true
        Task { @MainActor in
            while model.busy { try? await Task.sleep(for: .milliseconds(100)) }
            let active = await model.firewall.active()
            if active == false {
                sender.reply(toApplicationShouldTerminate: true)
                return
            }
            sender.activate()
            let alert = NSAlert()
            alert.messageText = active == true ? "Kill Switch ist aktiv" : "Status des Kill Switch unbekannt"
            alert.informativeText = "Wenn du die Sperre behältst, kann dein Internet ohne VPN gesperrt bleiben. Öffne Threadgate erneut, um die Sperre aufzuheben."
            alert.addButton(withTitle: "Sperre behalten")
            alert.addButton(withTitle: "Sperre aufheben")
            alert.addButton(withTitle: "Abbrechen").keyEquivalent = "\u{1b}"
            let quit: Bool
            switch alert.runModal() {
            case .alertFirstButtonReturn:
                quit = true
            case .alertSecondButtonReturn:
                quit = await model.firewall.set(false).succeeded
                if !quit {
                    let failure = NSAlert()
                    failure.messageText = "Die Sperre konnte nicht sicher aufgehoben werden."
                    failure.informativeText = "Threadgate bleibt geöffnet. Prüfe den Kill Switch."
                    failure.runModal()
                }
            default:
                quit = false
            }
            if !quit {
                model.quitting = false
                Self.quitRequested = false
            }
            sender.reply(toApplicationShouldTerminate: quit)
        }
        return .terminateLater
    }

    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool { false }
}
