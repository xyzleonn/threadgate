import Foundation

/// Everything here reads only local state: resolver settings, the routing
/// table and one name asked of our own resolver. No third party learns
/// anything from a check.
public enum LeakResult: Equatable, Sendable {
    case throughTunnel, outside, noRoute, unknown
}

/// The servers macOS asks by default: the first resolver of `scutil --dns`.
func defaultResolvers(_ output: String) -> [String] {
    var servers: [String] = []
    var inFirst = false
    for line in output.split(whereSeparator: \.isNewline) {
        if line.hasPrefix("resolver #") {
            if inFirst { break }
            inFirst = line == "resolver #1"
        } else if inFirst {
            let parts = line.split(whereSeparator: \.isWhitespace)
            if parts.count == 3, parts[0].hasPrefix("nameserver["), parts[1] == ":" {
                servers.append(String(parts[2]))
            }
        }
    }
    return servers
}

private let tunnelResolvers: Set = ["10.66.0.1", "fdd2:8840:f04b::1"]

func dnsLeak(_ servers: [String]) -> LeakResult {
    if servers.isEmpty { return .unknown }
    return servers.allSatisfy(tunnelResolvers.contains) ? .throughTunnel : .outside
}

func ipv6Leak(route: String?, tunnel: String?) -> LeakResult {
    guard let tunnel else { return .unknown }
    guard let route else { return .noRoute }
    let interface = route.split(whereSeparator: \.isNewline).lazy
        .map { $0.split(whereSeparator: \.isWhitespace) }
        .first { $0.count == 2 && $0[0] == "interface:" }?[1]
    guard let interface else { return .unknown }
    return interface == tunnel ? .throughTunnel : .outside
}

public func checkDNS() -> LeakResult {
    dnsLeak(defaultResolvers(commandOutput("/usr/sbin/scutil", ["--dns"]) ?? ""))
}

/// Asks the routing table where a public IPv6 address would go. Sends nothing.
public func checkIPv6(tunnel: String?) -> LeakResult {
    ipv6Leak(
        route: commandOutput("/sbin/route", ["-n", "get", "-inet6", "2606:4700:4700::1111"]),
        tunnel: tunnel)
}

func markerAnswered(_ output: String?) -> Bool {
    output?.split(whereSeparator: \.isNewline).contains("10.66.0.1") ?? false
}

/// The blocklist on the server adds this name. Asks the server directly: macOS
/// keeps the earlier "no such name" for hours after the blocker is installed.
/// `checkDNS` already covers whether the Mac uses this server.
public func blockerAnswers() -> Bool {
    markerAnswered(
        commandOutput(
            "/usr/bin/dig",
            ["@10.66.0.1", "+short", "+time=3", "+tries=1", "blocker.threadgate.home.arpa", "A"]))
}
