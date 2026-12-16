import Foundation
import Testing
@testable import SchleuseCore

@Test func decodesServerAnswers() throws {
    let status = try panelDecoder().decode(ServerStatus.self, from: Data(#"""
    {"version":"x","wireguard":{"up":true,"interface":"wg0","listenPort":51820},
     "checks":{"forwarding":"ok","dns":"unknown"},"devices":{"active":1,"total":2},
     "rxRate":10.5,"txRate":20,"endpointConfigured":true}
    """#.utf8))
    #expect(status.devices.total == 2 && status.txRate == 20 && status.checks.dns == "unknown")

    let devices = try panelDecoder().decode([PanelDevice].self, from: Data(#"""
    [{"id":null,"managed":false,"name":"A","kind":"laptop","mode":null,"status":"idle","ipv4":"10.66.0.2",
      "ipv6":null,"publicKey":"k","lastHandshakeAt":"2026-12-16T10:00:00.123456789Z",
      "rxBytesTotal":1,"txBytesTotal":2,"rxRate":0,"txRate":0,"createdAt":null},
     {"id":1,"managed":true,"name":"B","kind":"phone","mode":"full","status":"never","ipv4":"10.66.0.10",
      "ipv6":null,"publicKey":"k","lastHandshakeAt":null,
      "rxBytesTotal":0,"txBytesTotal":0,"rxRate":0,"txRate":0,"createdAt":"2026-12-16T10:00:00Z"}]
    """#.utf8))
    #expect(devices[0].lastHandshakeAt != nil && devices[1].lastHandshakeAt == nil)

    let traffic = try panelDecoder().decode(Traffic.self, from: Data(
        #"{"range":"24h","bucket":"hour","points":[{"t":"2026-12-16T10:00:00Z","rx":1,"tx":2}]}"#.utf8))
    #expect(traffic.points.first?.tx == 2)
}

@Test func readsServerErrors() {
    #expect(panelError(status: 401, body: Data(#"{"error":{"code":"unauthorized","message":"m"}}"#.utf8)) == .signedOut)
    // A wrong password is not an ended session.
    #expect(panelError(status: 401, body: Data(#"{"error":{"code":"invalid_password","message":"Falsch."}}"#.utf8))
        == .server("Falsch."))
    #expect(panelError(status: 409, body: Data(#"{"error":{"code":"no_admin","message":"m"}}"#.utf8)) == .noAdmin)
    #expect(panelError(status: 502, body: Data()) == .server("Der Server antwortet mit Fehler 502."))
}

@Test func describesDeviceStatus() {
    let now = Date(timeIntervalSince1970: 1_000_000)
    #expect(deviceStatusText("never", lastHandshake: nil, now: now) == "Noch nie verbunden")
    #expect(deviceStatusText("paused", lastHandshake: now, now: now) == "Pausiert")
    #expect(deviceStatusText("idle", lastHandshake: now - 7200, now: now) == "Zuletzt aktiv vor 2 Std.")
    #expect(formatBytes(1500) == "1,5 KB")
}
