import Foundation

/// What the connection screen shows. "Connected" alone is not enough: the
/// tunnel counts as safe only while the server answers through it.
public enum ConnectionPhase: Equatable, Sendable {
    case missing, disconnected, connecting, disconnecting
    /// The tunnel is up, the first answer is still outstanding.
    case checking
    case secured(latency: Int)
    /// The tunnel is up, but the server has not answered for a while.
    case unreachable
    case failed

    public static let replyValidFor: TimeInterval = 12
    public static let firstReplyWithin: TimeInterval = 8

    public static func from(
        state: TunnelState, latency: Int?, replyAge: TimeInterval?, upFor: TimeInterval,
        connectFailed: Bool, verificationFailed: Bool = false
    ) -> ConnectionPhase {
        switch state {
        case .missing: return .missing
        case .connecting: return .connecting
        case .disconnecting: return .disconnecting
        case .disconnected: return connectFailed ? .failed : .disconnected
        case .connected:
            if verificationFailed { return .unreachable }
            if let latency, let replyAge, (0...replyValidFor).contains(replyAge) { return .secured(latency: latency) }
            if replyAge == nil, upFor <= firstReplyWithin { return .checking }
            return .unreachable
        }
    }
}

/// The server address from `scutil --nc show <name>`. Only this one line is
/// read; the rest of that output is none of our business.
public func parseRemoteAddress(_ output: String) -> String? {
    for line in output.split(whereSeparator: \.isNewline) {
        let parts = line.trimmingCharacters(in: .whitespaces).split(separator: " ", maxSplits: 2)
        if parts.count == 3, parts[0] == "RemoteAddress", parts[1] == ":" { return String(parts[2]) }
    }
    return nil
}

/// The shape of the menu bar icon.
public enum MenuMark: Sendable, Equatable {
    case secured, idle, busy, problem
}

extension ConnectionPhase {
    public var menuMark: MenuMark {
        switch self {
        case .secured: .secured
        case .checking, .connecting, .disconnecting: .busy
        case .failed, .unreachable, .missing: .problem
        case .disconnected: .idle
        }
    }
}
