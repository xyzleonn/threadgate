import Foundation
import Observation
import SchleuseCore
import ServiceManagement

@MainActor @Observable
final class Model {
    static let shared = Model()

    private(set) var state = TunnelState.disconnected
    private(set) var rates = Rates.zero
    /// When this app first saw the tunnel up. macOS does not tell others
    /// when it was really established.
    private(set) var since: Date?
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

    /// The tunnel's name in the WireGuard app.
    let name = UserDefaults.standard.string(forKey: "tunnel") ?? "schleuse"
    private var last: (counters: Counters, at: Date)?
    private var busy = false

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
        state = next
        guard next == .connected else {
            since = nil
            last = nil
            rates = .zero
            return
        }
        since = since ?? Date()
        if let counters {
            let now = Date()
            if let last { rates = .between(last.counters, counters, seconds: now.timeIntervalSince(last.at)) }
            last = (counters, now)
        }
    }

    func toggle() {
        guard !busy, state != .missing else { return }
        busy = true
        let vpn = SystemVPN(name: name)
        let connect = state == .disconnected
        state = connect ? .connecting : .disconnecting
        Task {
            await Task.detached { connect ? vpn.connect() : vpn.disconnect() }.value
            try? await Task.sleep(for: .milliseconds(400))
            busy = false
            await refresh()
        }
    }
}
