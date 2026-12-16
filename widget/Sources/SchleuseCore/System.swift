import Darwin
import Foundation

/// Connect, disconnect and status through `scutil`, which works for the
/// tunnels of the WireGuard app without root.
public struct SystemVPN: Sendable {
    public let name: String
    public init(name: String) { self.name = name }

    public func state() -> TunnelState { TunnelState.parse(run("status")) }
    public func connect() { _ = run("start") }
    public func disconnect() { _ = run("stop") }

    private func run(_ verb: String) -> String {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/sbin/scutil")
        // Arguments are passed as a list, never through a shell.
        process.arguments = ["--nc", verb, name]
        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = pipe
        do { try process.run() } catch { return "" }
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        return String(decoding: data, as: UTF8.self)
    }
}

/// Counters of the interface that holds an address of the VPN network.
public func tunnelCounters(prefix: String = "10.66.0.") -> Counters? {
    var list: UnsafeMutablePointer<ifaddrs>?
    guard getifaddrs(&list) == 0, let first = list else { return nil }
    defer { freeifaddrs(list) }
    let entries = sequence(first: first, next: { $0.pointee.ifa_next }).map(\.pointee)

    let tunnel = entries.first { entry in
        guard let address = entry.ifa_addr, address.pointee.sa_family == UInt8(AF_INET) else { return false }
        var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
        getnameinfo(address, socklen_t(address.pointee.sa_len), &host, socklen_t(host.count), nil, 0, NI_NUMERICHOST)
        return String(decoding: host.prefix { $0 != 0 }.map(UInt8.init(bitPattern:)), as: UTF8.self)
            .hasPrefix(prefix)
    }
    guard let tunnel else { return nil }
    let name = String(cString: tunnel.ifa_name)

    for entry in entries where String(cString: entry.ifa_name) == name {
        guard entry.ifa_addr?.pointee.sa_family == UInt8(AF_LINK), let data = entry.ifa_data else { continue }
        let stats = data.assumingMemoryBound(to: if_data.self).pointee
        return Counters(down: stats.ifi_ibytes, up: stats.ifi_obytes)
    }
    return nil
}
