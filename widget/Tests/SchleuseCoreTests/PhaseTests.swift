import Foundation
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

@Test func requiresHealthyWireGuard() {
    #expect(Health.accepts(Data(#"{"status":"ok","wireguard":"up"}"#.utf8)))
    for json in [#"{"status":"degraded","wireguard":"down"}"#,
                 #"{"status":"ok","wireguard":"down"}"#,
                 #"{"status":"degraded","wireguard":"up"}"#, "{}", "invalid"] {
        #expect(!Health.accepts(Data(json.utf8)))
    }
}

@Test func onlyVerifiedConnectionsShowClosedLock() {
    for state: ConnectionPhase in [.checking, .unreachable, .missing, .connecting, .disconnecting, .failed, .disconnected] {
        #expect(state.menuSymbol != ConnectionPhase.secured(latency: 1).menuSymbol)
    }
}

@Test func rejectsFutureReplies() {
    #expect(phase(.connected, latency: 1, age: -100) == .unreachable)
    #expect(phase(.connected, latency: 1, age: 12) == .secured(latency: 1))
}

@Test func onlyPanelOriginAndLocalDownloads() {
    #expect(PanelOrigin.allows(PanelOrigin.base))
    for address in ["http://10.66.0.1:80/", "https://10.66.0.1:8787/", "http://10.66.0.10:8787/",
                    "http://user@10.66.0.1:8787/", "blob:http://10.66.0.11:8787/id"] {
        #expect(!PanelOrigin.allows(URL(string: address), download: true))
    }
    let blob = URL(string: "blob:http://10.66.0.1:8787/id")
    #expect(!PanelOrigin.allows(blob))
    #expect(PanelOrigin.allows(blob, download: true))
}

@Test func invalidRouteOrRejectedHealthFailsImmediately() {
    for age in [nil, 1.0] {
        let phase = ConnectionPhase.from(state: .connected, latency: 1, replyAge: age,
                                         upFor: 0, connectFailed: false, verificationFailed: true)
        #expect(phase == .unreachable)
    }
}
