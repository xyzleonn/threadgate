import Foundation

public enum TunnelState: Equatable, Sendable {
    case connected, connecting, disconnecting, disconnected
    /// No VPN configuration with this name exists.
    case missing

    /// Reads the output of `scutil --nc status <name>`; the first line is the state.
    public static func parse(_ output: String) -> TunnelState {
        switch output.split(whereSeparator: \.isNewline).first.map(String.init) {
        case "Connected": .connected
        case "Connecting": .connecting
        case "Disconnecting": .disconnecting
        case "Disconnected", "Invalid": .disconnected
        default: .missing
        }
    }
}

/// Byte counters of the tunnel interface, seen from this Mac.
public struct Counters: Equatable, Sendable {
    public var down: UInt32
    public var up: UInt32
    public init(down: UInt32, up: UInt32) {
        self.down = down
        self.up = up
    }
}

public struct Rates: Equatable, Sendable {
    public var down: Double
    public var up: Double
    public static let zero = Rates(down: 0, up: 0)

    /// The kernel counters are 32 bit and wrap around; `&-` handles one wrap.
    public static func between(_ old: Counters, _ new: Counters, seconds: Double) -> Rates {
        guard seconds > 0 else { return .zero }
        return Rates(
            down: Double(new.down &- old.down) / seconds,
            up: Double(new.up &- old.up) / seconds)
    }
}

public func formatRate(_ bytesPerSecond: Double) -> String {
    let units = ["B/s", "KB/s", "MB/s", "GB/s"]
    var value = max(0, bytesPerSecond)
    var unit = 0
    while value >= 1000, unit < units.count - 1 {
        value /= 1000
        unit += 1
    }
    let digits = unit == 0 || value >= 100 ? 0 : 1
    return String(format: "%.\(digits)f %@", locale: Locale(identifier: "de_DE"), value, units[unit])
}

public func formatDuration(_ seconds: TimeInterval) -> String {
    let total = max(0, Int(seconds))
    let (h, m, s) = (total / 3600, total / 60 % 60, total % 60)
    return h > 0 ? String(format: "%d:%02d:%02d", h, m, s) : String(format: "%d:%02d", m, s)
}
