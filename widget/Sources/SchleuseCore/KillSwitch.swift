import Foundation

/// The root-owned script installed by killswitch/install.sh. It is the only
/// thing this app may run as root, and it takes a single fixed word.
public struct KillSwitch: Sendable {
    public static let path = "/usr/local/libexec/schleuse-killswitch"
    public enum Verb: String, Sendable { case on, off, status }

    public init() {}

    public var installed: Bool { FileManager.default.isExecutableFile(atPath: Self.path) }

    /// Whether the firewall really blocks right now; nil if it cannot be asked.
    public func active() -> Bool? {
        switch run(.status) {
        case "on": true
        case "off": false
        default: nil
        }
    }

    @discardableResult
    public func run(_ verb: Verb) -> String? {
        guard installed else { return nil }
        return commandOutput("/usr/bin/sudo", ["-n", Self.path, verb.rawValue])?
            .trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// What has to happen to make the firewall match the user's wish. A lost
    /// tunnel changes nothing: that is the whole point.
    public static func correction(wanted: Bool, state: TunnelState, active: Bool) -> Verb? {
        if wanted, state == .connected, !active { return .on }
        if !wanted, active { return .off }
        return nil
    }
}

extension KillSwitch {
    public struct Result: Sendable {
        public let active: Bool?
        public let succeeded: Bool
    }

    public func set(_ enabled: Bool) -> Result {
        let completed = run(enabled ? .on : .off) != nil
        return Self.verify(enabled, completed: completed, actual: active())
    }

    static func verify(_ requested: Bool, completed: Bool, actual: Bool?) -> Result {
        Result(active: actual, succeeded: completed && actual == requested)
    }

    public func reconcile(wanted: Bool, state: TunnelState) -> Result {
        guard let active = active() else { return Result(active: nil, succeeded: false) }
        if let verb = Self.correction(wanted: wanted, state: state, active: active) {
            return set(verb == .on)
        }
        return Result(active: active, succeeded: true)
    }
}

/// One serialized owner for the privileged helper. No suspension between
/// changing the rules and reading back the result.
public actor Firewall {
    private let helper = KillSwitch()
    public init() {}

    public func active() -> Bool? { helper.active() }
    public func set(_ enabled: Bool) -> KillSwitch.Result { helper.set(enabled) }
    public func reconcile(wanted: Bool, state: TunnelState) -> KillSwitch.Result {
        helper.reconcile(wanted: wanted, state: state)
    }
}
