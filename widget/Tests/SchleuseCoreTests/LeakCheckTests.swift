import Testing

@testable import SchleuseCore

private let dns = """
DNS configuration

resolver #1
  nameserver[0] : 10.66.0.1
  nameserver[1] : fdd2:8840:f04b::1
  if_index : 24 (utun8)

resolver #2
  domain   : local
  nameserver[0] : 192.168.1.1

DNS configuration (for scoped queries)

resolver #1
  nameserver[0] : 192.168.1.1
"""

@Test func readsOnlyTheDefaultResolver() {
    #expect(defaultResolvers(dns) == ["10.66.0.1", "fdd2:8840:f04b::1"])
    #expect(defaultResolvers("").isEmpty)
}

@Test func dnsIsOnlySafeWhenEveryResolverIsTheTunnels() {
    #expect(dnsLeak(["10.66.0.1", "fdd2:8840:f04b::1"]) == .throughTunnel)
    #expect(dnsLeak(["10.66.0.1", "192.168.1.1"]) == .outside)
    #expect(dnsLeak([]) == .unknown)
}

@Test func ipv6IsSafeThroughTheTunnelOrNotAtAll() {
    let route = "   route to: 2606:4700:4700::1111\n  interface: utun8\n"
    #expect(ipv6Leak(route: route, tunnel: "utun8") == .throughTunnel)
    #expect(ipv6Leak(route: route.replacingOccurrences(of: "utun8", with: "en0"), tunnel: "utun8") == .outside)
    // `route` fails when the Mac has no IPv6 route: nothing can leak.
    #expect(ipv6Leak(route: nil, tunnel: "utun8") == .noRoute)
    #expect(ipv6Leak(route: route, tunnel: nil) == .unknown)
}

@Test func theBlockerAnswersOnlyWithTheMarkerAddress() {
    #expect(markerAnswered("10.66.0.1\n"))
    #expect(!markerAnswered(""))
    #expect(!markerAnswered(";; connection timed out; no servers could be reached\n"))
    #expect(!markerAnswered(nil))
}
