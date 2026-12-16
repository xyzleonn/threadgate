import Darwin
import Foundation

/// Connect, disconnect and status through `scutil`, which works for the
/// tunnels of the WireGuard app without root.
public struct SystemVPN: Sendable {
    public let name: String
    public init(name: String) { self.name = name }

    public func state() -> TunnelState { TunnelState.parse(run("status")) }
    public func serverAddress() -> String? { parseRemoteAddress(run("show")) }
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

private typealias Entry = ifaddrs

/// The interface that holds an address of the VPN network, and that address.
private func findTunnel(_ entries: [Entry], prefix: String) -> (interface: String, address: String)? {
    for entry in entries {
        guard let address = entry.ifa_addr, address.pointee.sa_family == UInt8(AF_INET) else { continue }
        var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
        getnameinfo(address, socklen_t(address.pointee.sa_len), &host, socklen_t(host.count), nil, 0, NI_NUMERICHOST)
        let text = String(decoding: host.prefix { $0 != 0 }.map(UInt8.init(bitPattern:)), as: UTF8.self)
        if text.hasPrefix(prefix) { return (String(cString: entry.ifa_name), text) }
    }
    return nil
}

private func withInterfaces<T>(_ body: ([Entry]) -> T?) -> T? {
    var list: UnsafeMutablePointer<ifaddrs>?
    guard getifaddrs(&list) == 0, let first = list else { return nil }
    defer { freeifaddrs(list) }
    return body(sequence(first: first, next: { $0.pointee.ifa_next }).map(\.pointee))
}

/// This Mac's address inside the tunnel.
public func tunnelAddress(prefix: String = "10.66.0.") -> String? {
    withInterfaces { findTunnel($0, prefix: prefix)?.address }
}

/// Byte counters of the tunnel interface, seen from this Mac.
public func tunnelCounters(prefix: String = "10.66.0.") -> Counters? {
    withInterfaces { entries in
        guard let name = findTunnel(entries, prefix: prefix)?.interface else { return nil }
        for entry in entries where String(cString: entry.ifa_name) == name {
            guard entry.ifa_addr?.pointee.sa_family == UInt8(AF_LINK), let data = entry.ifa_data else { continue }
            let stats = data.assumingMemoryBound(to: if_data.self).pointee
            return Counters(down: stats.ifi_ibytes, up: stats.ifi_obytes)
        }
        return nil
    }
}

/// Asks the server through the tunnel whether it is there. Returns the round
/// trip in milliseconds. No login, no data about this Mac.
public func probeServer(_ url: URL = URL(string: "http://10.66.0.1:8787/api/health")!) async -> Int? {
    var request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData)
    request.timeoutInterval = 3
    let start = ContinuousClock.now
    guard let (_, response) = try? await URLSession.shared.data(for: request),
        (response as? HTTPURLResponse)?.statusCode == 200
    else { return nil }
    let d = ContinuousClock.now - start
    return Int(d.components.seconds * 1000 + d.components.attoseconds / 1_000_000_000_000_000)
}
