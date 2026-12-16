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
    private(set) var rates: Rates?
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
    var shortcutAvailable = false
    private(set) var launchAtLogin = SMAppService.mainApp.status == .enabled
    private(set) var launchError: String?

    func refreshLoginStatus() {
        let status = SMAppService.mainApp.status
        launchAtLogin = status == .enabled
        launchError = status == .requiresApproval ? "Erlaube den Start in den Systemeinstellungen unter Anmeldeobjekte." : nil
    }

    func setLaunchAtLogin(_ enabled: Bool) {
        do {
            if enabled { try SMAppService.mainApp.register() }
            else { try SMAppService.mainApp.unregister() }
            refreshLoginStatus()
        } catch {
            refreshLoginStatus()
            if launchAtLogin != enabled && launchError == nil {
                launchError = "Autostart ließ sich nicht ändern."
            }
        }
    }

    /// What the user wants; `killActive` is what the firewall really does.
    var killSwitch = UserDefaults.standard.bool(forKey: "killSwitch") {
        didSet {
            UserDefaults.standard.set(killSwitch, forKey: "killSwitch")
            revision += 1
            lastKillCheck = .distantPast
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
    private(set) var sample: TunnelSample?
    private var last: (counters: Counters, at: ContinuousClock.Instant)?
    private var latency: Int?
    private var verificationFailed = false
    private var lastProbe: ContinuousClock.Instant?
    private var replyInstant: ContinuousClock.Instant?
    private var probeTask: Task<Void, Never>?
    private(set) var generation = 0
    let firewall = Firewall()
    var quitting = false
    private(set) var busy = false
    private var checkingFirewall = false
    private var revision = 0
    private var connectFailed = false
    private var missedGoal: TunnelState?
    var operationError: String? {
        switch missedGoal {
        case .disconnected: "Trennen nicht bestätigt. Prüfe den Tunnel in der WireGuard-App."
        case .connected: "Verbinden nicht bestätigt. Prüfe die WireGuard-App."
        default: nil
        }
    }

    private init() {
        Task {
            while !Task.isCancelled {
                await refresh()
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

    var isUp: Bool { state == .connected }

    private var asleep = false
    private var refreshID = 0

    func networkChanged(sleeping: Bool? = nil) {
        if let sleeping { asleep = sleeping }
        invalidateConnection()
        endpoint = nil
        lastKillCheck = .distantPast
        update()
        if !asleep { Task { await refresh() } }
    }

    func refresh() async {
        guard !asleep, !busy else { return }
        let vpn = SystemVPN(name: name)
        refreshID += 1
        let request = refreshID
        let snapshot = generation
        let (next, reading) = await Task.detached { vpn.snapshot() }.value
        if endpoint == nil, next != .missing {
            let address = await Task.detached { vpn.serverAddress() }.value
            guard snapshot == generation, request == refreshID else { return }
            endpoint = address
        }
        guard snapshot == generation, request == refreshID else { return }
        state = next
        if missedGoal == state { missedGoal = nil }
        if next == .connected {
            connectFailed = false
            since = since ?? Date()
            if sample?.interface != reading?.interface || sample?.address != reading?.address {
                invalidateConnection()
                since = Date()
            }
            sample = reading
            if let counters = reading?.counters {
                let now = ContinuousClock.now
                if let last { rates = .between(last.counters, counters, seconds: last.at.duration(to: now).secondsValue) }
                last = (counters, now)
            } else {
                last = nil
                rates = nil
            }
            if reading?.routesToPanel == true {
                probe()
            } else {
                invalidateConnection()
                verificationFailed = true
            }
        } else {
            invalidateConnection()
        }
        update()
        if !busy, killInstalled, Date().timeIntervalSince(lastKillCheck) >= 5 {
            await applyKillSwitch()
        }
    }

    /// Reads the firewall and corrects it if it differs from the wish.
    private func applyKillSwitch() async {
        guard !quitting, killInstalled, !busy, !checkingFirewall else { return }
        checkingFirewall = true
        defer { checkingFirewall = false }
        let request = revision
        lastKillCheck = Date()
        let wanted = killSwitch
        let current = state
        let result = await firewall.reconcile(wanted: wanted, state: current)
        guard request == revision else { return }
        record(result)
    }

    private func record(_ result: KillSwitch.Result) {
        if let active = result.active { killActive = active }
        killError = result.succeeded ? nil : "Kill Switch nicht bestätigt. Prüfe die Firewall und die Installation."
    }

    /// Opens the internet again without giving up the setting.
    func liftBlock() {
        guard !quitting, !busy, blocked else { return }
        busy = true
        revision += 1
        Task {
            record(await firewall.set(false))
            busy = false
            lastKillCheck = .distantPast
            await refresh()
        }
    }

    var panelAvailable: Bool {
        if case .secured = phase { return sample != nil }
        return false
    }

    private func update() {
        phase = .from(
            state: state, latency: latency,
            replyAge: replyInstant.map { $0.duration(to: .now).secondsValue },
            upFor: since.map { Date().timeIntervalSince($0) } ?? 0,
            connectFailed: connectFailed, verificationFailed: verificationFailed)
        if !panelAvailable { PanelWeb.stop() }
    }

    private func invalidateConnection() {
        PanelWeb.stop()
        generation += 1
        probeTask?.cancel()
        probeTask = nil
        since = nil
        sample = nil
        last = nil
        lastReply = nil
        latency = nil
        verificationFailed = false
        lastProbe = nil
        replyInstant = nil
        rates = nil
    }

    private func probe() {
        guard probeTask == nil, lastProbe.map({ $0.duration(to: .now) >= .seconds(5) }) ?? true else { return }
        let snapshot = generation
        lastProbe = .now
        probeTask = Task {
            let result = await probeServer()
            guard !Task.isCancelled, snapshot == generation else { return }
            probeTask = nil
            guard state == .connected else { return }
            guard sample?.routesToPanel == true else {
                invalidateConnection()
                verificationFailed = true
                update()
                return
            }
            verificationFailed = result == nil
            guard let result else {
                latency = nil
                update()
                return
            }
            latency = result
            lastReply = Date()
            replyInstant = .now
            update()
        }
    }

    func toggle() {
        guard !quitting, !busy, state == .connected || state == .disconnected else { return }
        revision += 1
        busy = true
        missedGoal = nil
        invalidateConnection()
        let vpn = SystemVPN(name: name)
        let connect = state == .disconnected
        connectFailed = false
        state = connect ? .connecting : .disconnecting
        update()
        let wanted = killSwitch
        Task {
            if connect && wanted {
                let result = await firewall.set(true)
                record(result)
                guard result.succeeded else {
                    busy = false
                    connectFailed = true
                    lastKillCheck = Date()
                    state = .disconnected
                    update()
                    return
                }
            }
            await Task.detached { connect ? vpn.connect() : vpn.disconnect() }.value
            // Wait until macOS reports the goal, at most 15 seconds.
            let goal: TunnelState = connect ? .connected : .disconnected
            let deadline = ContinuousClock.now + .seconds(15)
            var reached = false
            while ContinuousClock.now < deadline {
                try? await Task.sleep(for: .milliseconds(300))
                if await Task.detached(operation: { vpn.state() }).value == goal {
                    reached = true
                    break
                }
            }
            if !reached { missedGoal = goal }
            if !connect, killInstalled, reached {
                record(await firewall.set(false))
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

private extension Duration {
    var secondsValue: Double {
        Double(components.seconds) + Double(components.attoseconds) / 1e18
    }
}
