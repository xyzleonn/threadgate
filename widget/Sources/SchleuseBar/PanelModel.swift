import Observation
import SchleuseCore
import WebKit

/// What the server pages show and change. It loads while one of them is visible.
/// The session cookie lives in WebKit's store, which keeps it between launches.
@MainActor
@Observable
final class PanelModel {
    enum Access { case checking, login, noAdmin, ready }

    private(set) var access = Access.checking
    private(set) var status: ServerStatus?
    private(set) var devices = [PanelDevice]()
    private(set) var blocker: BlockerState?
    /// The server's panel is older than the app and has no blocker page.
    private(set) var blockerUnknown = false
    private(set) var endpoint = ""
    /// Total rate of the last two minutes.
    private(set) var samples = [Double]()
    private(set) var live = true
    private(set) var traffic: Traffic?
    private(set) var trafficError: String?
    private(set) var loginError: String?
    private(set) var loggingIn = false
    var range = TrafficRange.day

    private let client = PanelClient()
    private var store: WKHTTPCookieStore { WKWebsiteDataStore.default().httpCookieStore }
    private var lastBlockerFetch: ContinuousClock.Instant?

    /// Plain HTTP: nothing may leave unless the tunnel carries it.
    private var throughTunnel: Bool {
        Model.shared.panelAvailable && Model.shared.sample?.routesToPanel == true
    }

    private func cookie() async -> String? {
        await store.allCookies().first {
            $0.name == PanelClient.cookieName && $0.domain == PanelOrigin.base.host()
        }?.value
    }

    /// Every two seconds, like the web panel. Ends with the view.
    func run() async {
        while !Task.isCancelled {
            await refresh()
            try? await Task.sleep(for: .seconds(2))
        }
    }

    private func refresh(forceBlocker: Bool = false) async {
        guard throughTunnel else { return }
        guard let cookie = await cookie() else { return signedOut() }
        let needEndpoint = endpoint.isEmpty
        let needBlocker = forceBlocker
            || (!blockerUnknown && blocker == nil)
            || blocker?.pending == true
            || lastBlockerFetch.map({ $0.duration(to: .now) >= .seconds(30) }) ?? true
        do {
            async let statusReq: ServerStatus = client.get("status", cookie: cookie)
            async let devicesReq: [PanelDevice] = client.get("devices", cookie: cookie)
            async let settingsReq: PanelSettings? = needEndpoint ? client.get("settings", cookie: cookie) : nil
            async let blockerReq: (BlockerState?, Bool)? = needBlocker ? fetchBlocker(cookie: cookie) : nil

            let status = try await statusReq
            let devices = try await devicesReq
            if let loadedSettings = try await settingsReq {
                endpoint = loadedSettings.endpoint
            }
            let blockerResult = try await blockerReq
            guard !Task.isCancelled else { return }
            if let (loadedBlocker, unknown) = blockerResult {
                self.blocker = loadedBlocker
                blockerUnknown = unknown
                lastBlockerFetch = .now
            }
            self.status = status
            self.devices = devices
            samples = Array((samples + [status.rxRate + status.txRate]).suffix(60))
            access = .ready
            live = true
        } catch PanelError.signedOut {
            signedOut()
        } catch PanelError.noAdmin {
            access = .noAdmin
        } catch {
            guard !Task.isCancelled else { return }
            live = false
            if access == .checking { access = .ready }
        }
    }

    private func fetchBlocker(cookie: String) async throws(PanelError) -> (BlockerState?, Bool) {
        do {
            return (try await client.get("blocker", cookie: cookie), false)
        } catch PanelError.server {
            return (nil, true)
        }
    }

    func loadTraffic() async {
        traffic = nil
        trafficError = nil
        while !Task.isCancelled {
            if throughTunnel, let cookie = await cookie() {
                do {
                    let loaded: Traffic = try await client.get("stats/traffic?range=\(range.rawValue)", cookie: cookie)
                    guard !Task.isCancelled else { return }
                    traffic = loaded
                    trafficError = nil
                } catch {
                    guard !Task.isCancelled else { return }
                    trafficError = "Der Verlauf konnte nicht geladen werden."
                }
            }
            try? await Task.sleep(for: .seconds(traffic == nil ? 2 : 30))
        }
    }

    func login(password: String) async {
        guard throughTunnel, !loggingIn else { return }
        loggingIn = true
        loginError = nil
        defer { loggingIn = false }
        do {
            await store.setCookie(try await client.login(password: password))
            access = .checking
            await refresh()
        } catch PanelError.server(let message) {
            loginError = message
        } catch PanelError.noAdmin {
            access = .noAdmin
        } catch {
            loginError = "Keine Verbindung zum Server."
        }
    }

    /// One request with the session, then the fresh values.
    @discardableResult
    func perform<Value: Sendable>(
        _ action: @Sendable (PanelClient, String) async throws(PanelError) -> Value
    ) async throws(PanelError) -> Value {
        guard throughTunnel else { throw .offline }
        guard let cookie = await cookie() else {
            signedOut()
            throw .signedOut
        }
        do {
            let value = try await action(client, cookie)
            await refresh(forceBlocker: true)
            return value
        } catch {
            if error == .signedOut { signedOut() }
            throw error
        }
    }

    /// The server address was changed; read it again.
    func forgetEndpoint() { endpoint = "" }

    private func signedOut() {
        status = nil
        devices = []
        blocker = nil
        blockerUnknown = false
        lastBlockerFetch = nil
        endpoint = ""
        samples = []
        traffic = nil
        access = .login
    }
}
