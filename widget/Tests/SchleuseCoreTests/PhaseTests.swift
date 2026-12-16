import Testing

@testable import SchleuseCore

private func phase(
    _ state: TunnelState, latency: Int? = nil, age: Double? = nil, upFor: Double = 0, failed: Bool = false
) -> ConnectionPhase {
    .from(state: state, latency: latency, replyAge: age, upFor: upFor, connectFailed: failed)
}

@Test func connectedIsOnlySafeWithARecentReply() {
    #expect(phase(.connected, latency: 40, age: 3, upFor: 60) == .secured(latency: 40))
    #expect(phase(.connected, latency: 40, age: 30, upFor: 60) == .unreachable)
    #expect(phase(.connected, upFor: 2) == .checking)
    #expect(phase(.connected, upFor: 20) == .unreachable)
}

@Test func failureShowsOnlyWhileDisconnected() {
    #expect(phase(.disconnected, failed: true) == .failed)
    #expect(phase(.disconnected) == .disconnected)
    #expect(phase(.connecting, failed: true) == .connecting)
}

@Test func readsOnlyTheRemoteAddress() {
    let output = """
        <dictionary> {
          UserDefinedName : schleuse
          VPN : <dictionary> {
            Password : secret-reference
            RemoteAddress : 203.0.113.10:51820
          }
        }
        """
    #expect(parseRemoteAddress(output) == "203.0.113.10:51820")
    #expect(parseRemoteAddress("No service") == nil)
}
