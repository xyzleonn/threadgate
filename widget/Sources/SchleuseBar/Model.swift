import AppKit
import Foundation
import Observation
import SchleuseCore
import ServiceManagement
import UserNotifications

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

enum MenuDisplay: String, CaseIterable, Identifiable {
    case status, latency, traffic

    var id: String { rawValue }
    var title: String {
        switch self {
        case .status: "Nur Status"
        case .latency: "Serverlatenz"
        case .traffic: "Datenrate"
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
    private(set) var notificationsEnabled = UserDefaults.standard.bool(forKey: "connectionNotifications")
    private(set) var notificationError: String?
    private(set) var requestingNotifications = false
    private var alerts = ConnectionAlerts()
    private var alertTask: Task<Void, Never>?

    func setNotifications(_ enabled: Bool) {
        guard !requestingNotifications else { return }
        notificationError = nil
        if !enabled {
            notificationsEnabled = false
            UserDefaults.standard.set(false, forKey: "connectionNotifications")
            resetAlerts()
            return
        }
        requestingNotifications = true
        Task {
            defer { requestingNotifications = false }
            let granted = (try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert])) == true
            notificationsEnabled = granted
            UserDefaults.standard.set(granted, forKey: "connectionNotifications")
            if granted { updateAlerts() }
            else { notificationError = "Erlaube Mitteilungen in den Systemeinstellungen." }
        }
    }

    private func resetAlerts() {
        alertTask?.cancel()
        alertTask = nil
        alerts.reset()
    }

    private func updateAlerts() {
        guard notificationsEnabled, !asleep, !quitting else { return }
        let verified = panelAvailable
        if let event = alerts.update(verified: verified) { StatusNotifications.send(event) }
        if !alerts.isWaiting {
            alertTask?.cancel()
            alertTask = nil
        } else if alertTask == nil {
            alertTask = Task {
                do { try await Task.sleep(for: ConnectionAlerts.delay) } catch { return }
                alertTask = nil
                guard !asleep, !quitting, let event = alerts.deadlineReached() else { return }
                StatusNotifications.send(event)
            }
        }
    }

    var menuDisplay = MenuDisplay(rawValue: UserDefaults.standard.string(forKey: "menuDisplay") ?? "") ?? .status {
        didSet { UserDefaults.standard.set(menuDisplay.rawValue, forKey: "menuDisplay") }
    }

    var menuMetric: String? {
        guard case .secured(let milliseconds) = phase else { return nil }
        switch menuDisplay {
        case .status: return nil
        case .latency: return "\(milliseconds) ms"
        case .traffic: return rates.map { formatRate($0.down + $0.up) }
        }
    }

    var trafficThread = UserDefaults.standard.bool(forKey: "trafficThread") {
        didSet { UserDefaults.standard.set(trafficThread, forKey: "trafficThread") }
    }
    private(set) var trafficPulse = 0

    var hideSensitive = UserDefaults.standard.bool(forKey: "hideSensitive") {
        didSet { UserDefaults.standard.set(hideSensitive, forKey: "hideSensitive") }
    }

    var connectionSound = UserDefaults.standard.bool(forKey: "connectionSound") {
        didSet { UserDefaults.standard.set(connectionSound, forKey: "connectionSound") }
    }
    private var lastSound: ContinuousClock.Instant?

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
                let cause = error as NSError
                NSLog("login item: %@ %ld, status %ld", cause.domain, cause.code, SMAppService.mainApp.status.rawValue)
                launchError = "Autostart ließ sich nicht ändern (Fehler \(cause.code): \(cause.localizedDescription))"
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
    private var lastStatusCheck: ContinuousClock.Instant?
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
                // Poll every 1 s while connected (in-process getifaddrs for live
                // counters), and every 3 s while idle to avoid constant scutil forks.
                let interval: Duration = state == .connected ? .seconds(1) : .seconds(3)
                try? await Task.sleep(for: interval)
            }
        }
    }

    var isUp: Bool { state == .connected }

    private(set) var history = ConnectionHistory()
    private var asleep = false
    private var refreshID = 0

    func networkChanged(sleeping: Bool? = nil) {
        if let sleeping {
            asleep = sleeping
            history.record(sleeping ? .sleep : .wake)
        } else if !asleep {
            history.record(.networkChanged)
        }
        if asleep {
            alertTask?.cancel()
            alertTask = nil
        }
        invalidateConnection()
        endpoint = nil
        lastKillCheck = .distantPast
        update()
        if !asleep { Task { await refresh(forceStatus: true) } }
    }

    func refresh(forceStatus: Bool = false) async {
        guard !asleep, !busy else { return }
        let vpn = SystemVPN(name: name)
        refreshID += 1
        let request = refreshID
        let snapshot = generation
        let next: TunnelState
        let reading: TunnelSample?
        // Reuse the verified tunnel interface for up to 5 s via in-process
        // getifaddrs so live traffic stays 1 Hz without forking scutil every second.
        if !forceStatus, state == .connected, let current = sample,
           let checked = lastStatusCheck, checked.duration(to: .now) < .seconds(5),
           let fast = vpn.sampleInterface(current.interface), fast.address == current.address {
            next = .connected
            reading = fast
        } else {
            let result = await Task.detached { vpn.snapshot() }.value
            guard snapshot == generation, request == refreshID else { return }
            lastStatusCheck = .now
            (next, reading) = result
        }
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
                if let last {
                    let measured = Rates.between(last.counters, counters, seconds: last.at.duration(to: now).secondsValue)
                    rates = measured
                    if trafficThread, panelAvailable, measured.hasVisibleActivity { trafficPulse += 1 }
                }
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
        if endpoint == nil, next != .missing {
            let revision = generation
            let address = await Task.detached { vpn.serverAddress() }.value
            guard revision == generation, request == refreshID else { return }
            endpoint = address
        }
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
            await refresh(forceStatus: true)
        }
    }

    var panelAvailable: Bool {
        if case .secured = phase { return sample != nil }
        return false
    }

    private func update() {
        let wasVerified: Bool
        if case .secured = phase { wasVerified = true }
        else { wasVerified = false }
        phase = .from(
            state: state, latency: latency,
            replyAge: replyInstant.map { $0.duration(to: .now).secondsValue },
            upFor: since.map { Date().timeIntervalSince($0) } ?? 0,
            connectFailed: connectFailed, verificationFailed: verificationFailed)
        if !asleep { history.record(.status(state, verified: panelAvailable)) }
        updateAlerts()
        if connectionSound, !wasVerified, panelAvailable, !asleep, !quitting,
           lastSound.map({ $0.duration(to: .now) >= .seconds(8) }) ?? true {
            lastSound = .now
            NSSound(named: "Tink")?.play()
        }
    }

    private func invalidateConnection() {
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
        lastStatusCheck = nil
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
        resetAlerts()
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
            await refresh(forceStatus: true)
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
