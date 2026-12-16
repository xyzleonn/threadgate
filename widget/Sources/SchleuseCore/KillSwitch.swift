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
    public func run(_ verb: Verb) -> String {
        guard installed else { return "" }
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/sudo")
        // -n: never ask for a password, fail instead.
        process.arguments = ["-n", Self.path, verb.rawValue]
        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = FileHandle.nullDevice
        do { try process.run() } catch { return "" }
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// What has to happen to make the firewall match the user's wish. A lost
    /// tunnel changes nothing: that is the whole point.
    public static func correction(wanted: Bool, state: TunnelState, active: Bool) -> Verb? {
        if wanted, state == .connected, !active { return .on }
        if !wanted, active { return .off }
        return nil
    }
}
