import Foundation

public enum PanelError: Error, Equatable {
    /// No session, or it has ended.
    case signedOut
    /// The server has no admin account yet.
    case noAdmin
    /// The server's own German message, e.g. for a wrong password.
    case server(String)
    case offline
}

/// The panel's API, spoken only through the tunnel. The caller keeps the
/// session cookie; nothing is stored here.
public struct PanelClient: Sendable {
    public static let cookieName = "schleuse_session"
    private let session: URLSession
    private let base: URL

    public init() { self.init(base: PanelOrigin.base) }

    /// Another address and `protocols` are only for tests.
    init(base: URL, protocols: [AnyClass] = []) {
        self.base = base
        let config = URLSessionConfiguration.ephemeral
        config.httpShouldSetCookies = false
        config.timeoutIntervalForRequest = 4
        config.urlCache = nil
        if !protocols.isEmpty { config.protocolClasses = protocols }
        session = URLSession(configuration: config, delegate: NoRedirect(), delegateQueue: nil)
    }

    public func get<T: Decodable>(_ path: String, cookie: String) async throws(PanelError) -> T {
        var request = URLRequest(url: url(path))
        request.setValue("\(Self.cookieName)=\(cookie)", forHTTPHeaderField: "Cookie")
        let (data, _) = try await send(request)
        guard let value = try? panelDecoder().decode(T.self, from: data) else {
            throw .server("Unerwartete Antwort vom Server.")
        }
        return value
    }

    /// Returns the session cookie. The password goes into this one request only.
    public func login(password: String) async throws(PanelError) -> HTTPCookie {
        var request = URLRequest(url: url("auth/login"))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try? JSONEncoder().encode(["password": password])
        let (_, response) = try await send(request)
        let headers = response.allHeaderFields as? [String: String] ?? [:]
        guard let cookie = HTTPCookie.cookies(withResponseHeaderFields: headers, for: url("auth/login"))
            .first(where: { $0.name == Self.cookieName })
        else { throw .server("Der Server hat keine Sitzung geöffnet.") }
        return cookie
    }

    /// The private key is in the answer and nowhere else, not even on the server.
    public func createDevice(name: String, kind: String, mode: String, cookie: String)
        async throws(PanelError) -> DeviceSetup {
        try setup(await write("POST", "devices", ["name": name, "kind": kind, "mode": mode], cookie: cookie))
    }

    /// New keys, same address. The old configuration stops working at once.
    public func reissueDevice(_ id: Int, mode: String, cookie: String) async throws(PanelError) -> DeviceSetup {
        try setup(await write("POST", "devices/\(id)/reissue", ["mode": mode], cookie: cookie))
    }

    public func updateDevice(_ id: Int, name: String, kind: String, cookie: String) async throws(PanelError) {
        _ = try await write("PATCH", "devices/\(id)", ["name": name, "kind": kind], cookie: cookie)
    }

    public func setPaused(_ id: Int, _ paused: Bool, cookie: String) async throws(PanelError) {
        _ = try await write("PATCH", "devices/\(id)", ["paused": paused], cookie: cookie)
    }

    public func deleteDevice(_ id: Int, cookie: String) async throws(PanelError) {
        _ = try await write("DELETE", "devices/\(id)", nil as [String: String]?, cookie: cookie)
    }

    public func saveNetwork(endpoint: String, dns: [String], mtu: Int, cookie: String)
        async throws(PanelError) -> PanelSettings {
        struct Network: Encodable { let endpoint: String, dns: [String], mtu: Int }
        let data = try await write("PATCH", "settings", Network(endpoint: endpoint, dns: dns, mtu: mtu), cookie: cookie)
        guard let saved = try? panelDecoder().decode(PanelSettings.self, from: data) else {
            throw .server("Unerwartete Antwort vom Server.")
        }
        return saved
    }

    public func changePassword(current: String, new: String, cookie: String) async throws(PanelError) {
        _ = try await write("PUT", "auth/password", ["current": current, "new": new], cookie: cookie)
    }

    /// Replaces the exceptions and the switched-off lists.
    public func saveBlocker(allow: [String], disabled: [String], cookie: String) async throws(PanelError) {
        _ = try await write("PUT", "blocker", ["allow": allow, "disabled": disabled], cookie: cookie)
    }

    public func refreshBlocker(cookie: String) async throws(PanelError) {
        _ = try await write("POST", "blocker/refresh", nil as [String: String]?, cookie: cookie)
    }

    /// Stops blocking for that long; 0 ends the pause.
    public func pauseBlocker(minutes: Int, cookie: String) async throws(PanelError) {
        _ = try await write("POST", "blocker/pause", ["minutes": minutes], cookie: cookie)
    }

    public func checkBlocker(_ domain: String, cookie: String) async throws(PanelError) -> BlockerCheck {
        try await get(checkPath(domain), cookie: cookie)
    }

    /// Ends this session, or every session including this one.
    public func logout(everywhere: Bool, cookie: String) async throws(PanelError) {
        _ = try await write("POST", everywhere ? "auth/logout-all" : "auth/logout", nil as [String: String]?, cookie: cookie)
    }

    /// Devices and settings of the server, without the devices' private keys.
    public func backup(cookie: String) async throws(PanelError) -> (data: Data, filename: String) {
        var request = URLRequest(url: url("backup"))
        request.timeoutInterval = 30
        request.setValue("\(Self.cookieName)=\(cookie)", forHTTPHeaderField: "Cookie")
        let (data, response) = try await send(request)
        return (data, backupName(response.value(forHTTPHeaderField: "Content-Disposition")))
    }

    private func setup(_ data: Data) throws(PanelError) -> DeviceSetup {
        struct Issued: Decodable { let setup: DeviceSetup }
        guard let issued = try? JSONDecoder().decode(Issued.self, from: data) else {
            throw .server("Unerwartete Antwort vom Server.")
        }
        return issued.setup
    }

    private struct Session: Decodable { let csrfToken: String }

    /// Every change needs the session's CSRF token, so it is asked for first.
    private func write(_ method: String, _ path: String, _ body: (some Encodable)?, cookie: String)
        async throws(PanelError) -> Data {
        let session: Session = try await get("auth/session", cookie: cookie)
        var request = URLRequest(url: url(path))
        request.httpMethod = method
        // Longer than for reading: a change cut off halfway would lose the only copy of a key.
        request.timeoutInterval = 15
        request.setValue("\(Self.cookieName)=\(cookie)", forHTTPHeaderField: "Cookie")
        request.setValue(session.csrfToken, forHTTPHeaderField: "X-CSRF-Token")
        if let body {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try? JSONEncoder().encode(body)
        }
        return try await send(request).0
    }

    private func url(_ path: String) -> URL { URL(string: base.absoluteString + "api/" + path)! }

    private func send(_ request: URLRequest) async throws(PanelError) -> (Data, HTTPURLResponse) {
        guard let (data, response) = try? await session.data(for: request),
            let http = response as? HTTPURLResponse
        else { throw .offline }
        if (200..<300).contains(http.statusCode) { return (data, http) }
        throw panelError(status: http.statusCode, body: data)
    }
}

/// The input is free text, so everything that could end the value is escaped.
func checkPath(_ domain: String) -> String {
    let safe = CharacterSet.alphanumerics.union(CharacterSet(charactersIn: ".-_"))
    return "blocker/check?domain=" + (domain.addingPercentEncoding(withAllowedCharacters: safe) ?? "")
}

/// The name the server suggests, without any folders in it.
func backupName(_ disposition: String?) -> String {
    let parts = disposition?.components(separatedBy: "filename=\"") ?? []
    let name = parts.count > 1 ? (String(parts[1].prefix { $0 != "\"" }) as NSString).lastPathComponent : ""
    return name.isEmpty || name.hasPrefix(".") ? "schleuse-backup.db" : name
}

func panelError(status: Int, body: Data) -> PanelError {
    struct Body: Decodable {
        struct Detail: Decodable { let code: String, message: String }
        let error: Detail
    }
    let detail = (try? JSONDecoder().decode(Body.self, from: body))?.error
    if detail?.code == "no_admin" { return .noAdmin }
    if detail?.code == "unauthorized" { return .signedOut }
    return .server(detail?.message ?? "Der Server antwortet mit Fehler \(status).")
}
