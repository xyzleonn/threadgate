import AppKit
import Foundation
import Observation
import SchleuseCore
import ServiceManagement

enum Appearance: String, CaseIterable, Identifiable {
    case system, light, dark
    var id: String { rawValue }
    var label: String {
        switch self {
        case .system: "Wie das System"
        case .light: "Hell"
        case .dark: "Dunkel"
        }
    }
    var nsAppearance: NSAppearance? {
        switch self {
        case .system: nil
        case .light: NSAppearance(named: .aqua)
        case .dark: NSAppearance(named: .darkAqua)
        }
    }
}

@MainActor @Observable
final class Model {
    static let shared = Model()

    private(set) var state = TunnelState.disconnected
    private(set) var phase = ConnectionPhase.disconnected
    private(set) var rates = Rates.zero
    /// When this app first saw the tunnel up. macOS does not tell others
    /// when it was really established.
    private(set) var since: Date?
    /// When the server last answered through the tunnel.
    private(set) var lastReply: Date?
    private(set) var endpoint: String?

    var appearance = Appearance(rawValue: UserDefaults.standard.string(forKey: "appearance") ?? "") ?? .system {
        didSet {
            UserDefaults.standard.set(appearance.rawValue, forKey: "appearance")
            NSApp.appearance = appearance.nsAppearance
        }
    }
    var launchAtLogin = SMAppService.mainApp.status == .enabled {
        didSet {
            do {
                if launchAtLogin { try SMAppService.mainApp.register() }
                else { try SMAppService.mainApp.unregister() }
            } catch {
                launchError = "Autostart ließ sich nicht ändern."
            }
        }
    }
    private(set) var launchError: String?

    /// What the user wants; `killActive` is what the firewall really does.
    var killSwitch = UserDefaults.standard.bool(forKey: "killSwitch") {
        didSet {
            UserDefaults.standard.set(killSwitch, forKey: "killSwitch")
            Task { await applyKillSwitch() }
        }
    }
    private(set) var killActive = false
    private(set) var killError: String?
    let killInstalled = KillSwitch().installed
    /// Traffic is blocked and there is no tunnel to carry it.
    var blocked: Bool { killActive && state != .connected }
    private var lastKillCheck = Date.distantPast

    /// The tunnel's name in the WireGuard app.
    let name = UserDefaults.standard.string(forKey: "tunnel") ?? "schleuse"
    private var last: (counters: Counters, at: Date)?
    private var latency: Int?
    private var lastProbe = Date.distantPast
    private var probing = false
    private var busy = false
    private var connectFailed = false

    private init() {
        Task {
            while !Task.isCancelled {
                await refresh()
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

    var isUp: Bool { state == .connected }

    func refresh() async {
        let vpn = SystemVPN(name: name)
        let (next, counters) = await Task.detached { (vpn.state(), tunnelCounters()) }.value
        if endpoint == nil, next != .missing {
            endpoint = await Task.detached { vpn.serverAddress() }.value
        }
        state = next
        if next == .connected {
            connectFailed = false
            since = since ?? Date()
            if let counters {
                let now = Date()
                if let last { rates = .between(last.counters, counters, seconds: now.timeIntervalSince(last.at)) }
                last = (counters, now)
            }
            probe()
        } else {
            since = nil
            last = nil
            lastReply = nil
            latency = nil
            lastProbe = .distantPast
            rates = .zero
        }
        update()
        if !busy, killInstalled, Date().timeIntervalSince(lastKillCheck) >= 5 {
            await applyKillSwitch()
        }
    }

    /// Reads the firewall and corrects it if it differs from the wish.
    private func applyKillSwitch() async {
        guard killInstalled else { return }
        lastKillCheck = Date()
        let wanted = killSwitch
        let current = state
        let result = await Task.detached { () -> Bool? in
            let guardian = KillSwitch()
            guard let active = guardian.active() else { return nil }
            guard let verb = KillSwitch.correction(wanted: wanted, state: current, active: active) else { return active }
            guardian.run(verb)
            return guardian.active()
        }.value
        killActive = result ?? killActive
        killError = result == nil ? "Die Firewall lässt sich nicht abfragen. Installiere den Kill Switch neu." : nil
    }

    /// Opens the internet again without giving up the setting.
    func liftBlock() {
        Task {
            await Task.detached { _ = KillSwitch().run(.off) }.value
            lastKillCheck = .distantPast
            await refresh()
        }
    }

    private func update() {
        phase = .from(
            state: state, latency: latency,
            replyAge: lastReply.map { Date().timeIntervalSince($0) },
            upFor: since.map { Date().timeIntervalSince($0) } ?? 0,
            connectFailed: connectFailed)
    }

    private func probe() {
        guard !probing, Date().timeIntervalSince(lastProbe) >= 5 else { return }
        probing = true
        lastProbe = Date()
        Task {
            let result = await probeServer()
            probing = false
            guard state == .connected, let result else { return }
            latency = result
            lastReply = Date()
            update()
        }
    }

    func toggle() {
        guard !busy, state != .missing else { return }
        busy = true
        let vpn = SystemVPN(name: name)
        let connect = state == .disconnected
        connectFailed = false
        state = connect ? .connecting : .disconnecting
        update()
        let wanted = killSwitch
        Task {
            // Block before connecting, so nothing slips out in between; lift it
            // before disconnecting, because that is what the user asked for.
            await Task.detached {
                if connect, wanted { KillSwitch().run(.on) }
                if !connect { KillSwitch().run(.off) }
                connect ? vpn.connect() : vpn.disconnect()
            }.value
            // Wait until macOS reports the goal, at most 15 seconds.
            let goal: TunnelState = connect ? .connected : .disconnected
            for _ in 0..<50 {
                try? await Task.sleep(for: .milliseconds(300))
                if await Task.detached(operation: { vpn.state() }).value == goal { break }
            }
            busy = false
            lastKillCheck = .distantPast
            await refresh()
            if connect, state == .disconnected {
                connectFailed = true
                update()
            }
        }
    }
}
