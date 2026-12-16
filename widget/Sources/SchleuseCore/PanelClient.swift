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

    /// Another address is only for tests against a local server.
    init(base: URL) {
        self.base = base
        let config = URLSessionConfiguration.ephemeral
        config.httpShouldSetCookies = false
        config.timeoutIntervalForRequest = 4
        config.urlCache = nil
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

    private func url(_ path: String) -> URL { URL(string: base.absoluteString + "api/" + path)! }

    private func send(_ request: URLRequest) async throws(PanelError) -> (Data, HTTPURLResponse) {
        guard let (data, response) = try? await session.data(for: request),
            let http = response as? HTTPURLResponse
        else { throw .offline }
        if http.statusCode == 200 { return (data, http) }
        throw panelError(status: http.statusCode, body: data)
    }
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
