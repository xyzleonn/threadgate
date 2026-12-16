import Darwin
import Foundation

/// Connect, disconnect and status through `scutil`, which works for the
/// tunnels of the WireGuard app without root.
public struct SystemVPN: Sendable {
    public let name: String
    public init(name: String) { self.name = name }

    public func state() -> TunnelState { TunnelState.parse(run("status")) }
    public func snapshot() -> (TunnelState, TunnelSample?) {
        let output = run("status")
        let state = TunnelState.parse(output)
        guard state == .connected, let name = tunnelInterface(output) else { return (state, nil) }
        return (state, sample(interface: name))
    }

    public func serverAddress() -> String? { parseRemoteAddress(run("show")) }
    public func connect() { _ = run("start") }
    public func disconnect() { _ = run("stop") }

    private func run(_ verb: String) -> String {
        commandOutput("/usr/sbin/scutil", ["--nc", verb, name]) ?? ""
    }
}

private typealias Entry = ifaddrs

func tunnelInterface(_ status: String) -> String? {
    let names = Set(status.split(whereSeparator: \.isNewline).compactMap { line -> String? in
        let parts = line.split(whereSeparator: \.isWhitespace)
        guard parts.count == 3, parts[0] == "InterfaceName", parts[1] == ":" else { return nil }
        return String(parts[2])
    })
    guard names.count == 1, let name = names.first, name.hasPrefix("utun"),
          UInt32(name.dropFirst(4)) != nil else { return nil }
    return name
}

public struct TunnelSample: Sendable {
    public let interface: String
    public let address: String
    public let counters: Counters?
}

private func withInterfaces<T>(_ body: ([Entry]) -> T?) -> T? {
    var list: UnsafeMutablePointer<ifaddrs>?
    guard getifaddrs(&list) == 0, let first = list else { return nil }
    defer { freeifaddrs(list) }
    return body(sequence(first: first, next: { $0.pointee.ifa_next }).map(\.pointee))
}

private func sample(interface: String) -> TunnelSample? {
    withInterfaces { entries in
        var counters: Counters?
        var ip: String?
        for entry in entries where String(cString: entry.ifa_name) == interface {
            guard entry.ifa_flags & UInt32(IFF_UP) != 0, let address = entry.ifa_addr else { continue }
            if address.pointee.sa_family == UInt8(AF_LINK), let data = entry.ifa_data {
                let stats = data.assumingMemoryBound(to: if_data.self).pointee
                counters = Counters(down: stats.ifi_ibytes, up: stats.ifi_obytes)
            } else if address.pointee.sa_family == UInt8(AF_INET) {
                var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
                guard getnameinfo(address, socklen_t(address.pointee.sa_len), &host, socklen_t(host.count),
                                  nil, 0, NI_NUMERICHOST) == 0 else { continue }
                let text = String(decoding: host.prefix { $0 != 0 }.map(UInt8.init(bitPattern:)), as: UTF8.self)
                if text.hasPrefix("10.66.0.") { ip = text }
            }
        }
        guard let ip else { return nil }
        return TunnelSample(interface: interface, address: ip, counters: counters)
    }
}

/// Asks the server through the tunnel whether it is there. Returns the round
/// trip in milliseconds. No login, no data about this Mac.
private final class NoRedirect: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}

public func probeServer() async -> Int? {
    let url = PanelOrigin.base.appendingPathComponent("api/health")
    var request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData)
    request.timeoutInterval = 3
    request.httpShouldHandleCookies = false
    let start = ContinuousClock.now
    guard let (data, response) = try? await URLSession.shared.data(for: request, delegate: NoRedirect()),
        response.url == url, (response as? HTTPURLResponse)?.statusCode == 200,
        Health.accepts(data)
    else { return nil }
    let d = ContinuousClock.now - start
    return Int(d.components.seconds * 1000 + d.components.attoseconds / 1_000_000_000_000_000)
}

struct Health: Decodable {
    let status: String
    let wireguard: String

    static func accepts(_ data: Data) -> Bool {
        guard let report = try? JSONDecoder().decode(Self.self, from: data) else { return false }
        return report.status == "ok" && report.wireguard == "up"
    }
}

public enum PanelOrigin {
    public static let base = URL(string: "http://10.66.0.1:8787/")!

    public static func allows(_ url: URL?, download: Bool = false) -> Bool {
        guard let url else { return false }
        if download && url.scheme == "blob" {
            return url.absoluteString.hasPrefix("blob:" + base.absoluteString)
        }
        return url.scheme == base.scheme && url.host() == base.host() && url.port == base.port
            && url.user == nil && url.password == nil
    }
}

extension TunnelSample {
    /// Ask the kernel which local address it would select. UDP connect
    /// without send does not exchange packets with the panel.
    public var routesToPanel: Bool {
        let fd = socket(AF_INET, SOCK_DGRAM, 0)
        guard fd >= 0 else { return false }
        defer { close(fd) }
        var remote = sockaddr_in()
        remote.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        remote.sin_family = sa_family_t(AF_INET)
        remote.sin_port = UInt16(8787).bigEndian
        remote.sin_addr.s_addr = inet_addr("10.66.0.1")
        guard withUnsafePointer(to: &remote, { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                Darwin.connect(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }) == 0 else { return false }
        var local = sockaddr_in()
        var size = socklen_t(MemoryLayout<sockaddr_in>.size)
        let result = withUnsafeMutablePointer(to: &local) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { getsockname(fd, $0, &size) }
        }
        return result == 0 && local.sin_addr.s_addr == inet_addr(address)
    }
}
