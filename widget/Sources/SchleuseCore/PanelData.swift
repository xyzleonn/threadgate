import Foundation

/// What the overview reads from the server, see docs/api.md. Only the fields
/// the app shows are decoded.
public struct ServerStatus: Decodable, Sendable, Equatable {
    public struct WireGuard: Decodable, Sendable, Equatable {
        public let up: Bool
        public let listenPort: Int
    }
    public struct Checks: Decodable, Sendable, Equatable {
        public let forwarding: String
        public let dns: String
    }
    public struct Counts: Decodable, Sendable, Equatable {
        public let active: Int
        public let total: Int
    }
    public let endpointConfigured: Bool
    public let wireguard: WireGuard
    public let checks: Checks
    public let devices: Counts
    /// What the server receives and sends: its `tx` is the devices' download.
    public let rxRate: Double
    public let txRate: Double
}

public struct PanelDevice: Decodable, Sendable, Equatable, Identifiable {
    /// The server's id; nil for the emergency device from wg0.conf.
    public let number: Int?
    public let mode: String?
    public let managed: Bool
    public let name: String
    public let kind: String
    public let status: String
    public let ipv4: String
    public let lastHandshakeAt: Date?
    public let rxBytesTotal: Int64
    public let txBytesTotal: Int64
    public let rxRate: Double
    public let txRate: Double
    public var id: String { ipv4 }

    private enum CodingKeys: String, CodingKey {
        case number = "id"
        case mode, managed, name, kind, status, ipv4, lastHandshakeAt, rxBytesTotal, txBytesTotal, rxRate, txRate
    }
}

/// What a new device needs, delivered exactly once. Keep it in memory only.
public struct DeviceSetup: Decodable, Sendable, CustomStringConvertible, CustomReflectable {
    public let config: String
    public let filename: String
    public let qrSvg: String
    /// The configuration holds a private key: never print it.
    public var description: String { "DeviceSetup(\(filename))" }
    public var customMirror: Mirror { Mirror(self, children: []) }
}

public enum TrafficRange: String, CaseIterable, Sendable, Identifiable {
    case day = "24h", week = "7d", month = "30d"
    public var id: String { rawValue }
}

public struct Traffic: Decodable, Sendable, Equatable {
    public struct Point: Decodable, Sendable, Equatable, Identifiable {
        public let t: Date
        public let rx: Int64
        public let tx: Int64
        public var id: Date { t }
    }
    public let points: [Point]
}

public struct PanelSettings: Decodable, Sendable {
    public struct Network: Decodable, Sendable {
        public let ipv4: String
        public let ipv6: String
    }
    public let endpoint: String
    public let dns: [String]
    public let mtu: Int
    public let version: String
    public let network: Network
}

/// The DNS blocker on the server and your choices for it.
public struct BlockerState: Decodable, Sendable, Equatable {
    public struct List: Decodable, Sendable, Equatable, Identifiable {
        public let id: String
        public let name: String
        public let enabled: Bool
    }
    public let installed: Bool
    public let count: Int
    /// When the lists were last downloaded.
    public let updatedAt: Date?
    /// The server has not taken over the latest change yet.
    public let pending: Bool
    public let failed: Bool
    /// Set while the server blocks nothing on request.
    public let pausedUntil: Date?
    public let allow: [String]
    public let lists: [List]
}

/// What the active blocklist does with one domain.
public struct BlockerCheck: Decodable, Sendable, Equatable {
    public let domain: String
    public let blocked: Bool
    public let rule: String?
    public let lists: [String]
    /// One of your exceptions covers it.
    public let allowed: Bool
}

/// "1.1.1.1, 9.9.9.9" becomes a list; the server checks the addresses.
public func splitList(_ text: String) -> [String] {
    text.split { $0 == "," || $0 == ";" || $0.isWhitespace }.map(String.init)
}

extension PanelError {
    public var message: String {
        switch self {
        case .signedOut: "Deine Sitzung ist abgelaufen. Melde dich neu an."
        case .noAdmin: "Es gibt noch kein Konto auf dem Server."
        case .server(let message): message
        case .offline: "Keine Verbindung zum Server. Ist dein VPN verbunden?"
        }
    }
}

/// The server writes RFC 3339, with or without fractions of a second.
public func panelDecoder() -> JSONDecoder {
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .custom { decoder in
        var text = try decoder.singleValueContainer().decode(String.self)
        if let fraction = text.range(of: #"\.\d+"#, options: .regularExpression) { text.removeSubrange(fraction) }
        guard let date = ISO8601DateFormatter().date(from: text) else {
            throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: "no RFC 3339 date"))
        }
        return date
    }
    return decoder
}

public func formatBytes(_ bytes: Int64) -> String {
    let rate = formatRate(Double(bytes))
    return String(rate.dropLast(2))
}

/// Says no more than the handshake data supports.
public func deviceStatusText(_ status: String, lastHandshake: Date?, now: Date) -> String {
    if status == "paused" { return "Pausiert" }
    guard status != "never", let lastHandshake else { return "Noch nie verbunden" }
    if status == "active" { return "Aktiv" }
    let seconds = Int(max(0, now.timeIntervalSince(lastHandshake)))
    let ago = switch seconds {
    case ..<60: "gerade eben"
    case ..<3600: "vor \(seconds / 60) Min."
    case ..<86400: "vor \(seconds / 3600) Std."
    case ..<172_800: "vor 1 Tag"
    default: "vor \(seconds / 86400) Tagen"
    }
    return "Zuletzt aktiv \(ago)"
}
