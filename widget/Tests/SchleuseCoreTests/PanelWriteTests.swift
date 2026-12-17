import Foundation
import Testing
@testable import SchleuseCore

/// Answers instead of the server and remembers what was asked.
private final class Stub: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var requests = [(method: String, path: String, csrf: String?, cookie: String?, body: String)]()
    nonisolated(unsafe) static var status = 200
    nonisolated(unsafe) static var answer = ""

    override class func canInit(with _: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}
    override func startLoading() {
        var body = Data()
        if let stream = request.httpBodyStream {
            stream.open()
            var buffer = [UInt8](repeating: 0, count: 4096)
            while case let count = stream.read(&buffer, maxLength: buffer.count), count > 0 {
                body.append(contentsOf: buffer.prefix(count))
            }
        }
        let path = request.url!.path
        Self.requests.append((
            request.httpMethod ?? "", path, request.value(forHTTPHeaderField: "X-CSRF-Token"),
            request.value(forHTTPHeaderField: "Cookie"), String(decoding: body, as: UTF8.self)))
        let session = path.hasSuffix("auth/session")
        let response = HTTPURLResponse(
            url: request.url!, statusCode: session ? 200 : Self.status, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data((session ? #"{"csrfToken":"t0k","expiresAt":"2027-01-01T00:00:00Z"}"# : Self.answer).utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}

private func stubbed(status: Int, answer: String = "") -> PanelClient {
    Stub.requests = []
    Stub.status = status
    Stub.answer = answer
    return PanelClient(base: URL(string: "http://panel.test/")!, protocols: [Stub.self])
}

private let issued = #"{"device":{},"setup":{"config":"c","filename":"f.conf","qrSvg":"<svg/>"}}"#

@Suite(.serialized) struct PanelWrites {
    @Test func createSendsTheSessionsCsrfTokenAndReturnsTheSetup() async throws {
        let client = stubbed(status: 201, answer: issued)
        let setup = try await client.createDevice(name: "Tab", kind: "tablet", mode: "full", cookie: "abc")
        #expect(setup.filename == "f.conf" && setup.config == "c" && setup.qrSvg == "<svg/>")
        #expect(Stub.requests.map(\.path) == ["/api/auth/session", "/api/devices"])
        let write = Stub.requests[1]
        #expect(write.method == "POST" && write.csrf == "t0k" && write.cookie == "schleuse_session=abc")
        let body = try JSONDecoder().decode([String: String].self, from: Data(write.body.utf8))
        #expect(body == ["name": "Tab", "kind": "tablet", "mode": "full"])
    }

    @Test func changesUseTheMethodsOfTheApi() async throws {
        var client = stubbed(status: 200, answer: "{}")
        try await client.updateDevice(7, name: "N", kind: "phone", cookie: "c")
        #expect(Stub.requests.last?.method == "PATCH" && Stub.requests.last?.path == "/api/devices/7")
        try await client.setPaused(7, true, cookie: "c")
        #expect(Stub.requests.last?.body == #"{"paused":true}"#)

        client = stubbed(status: 204)
        try await client.deleteDevice(7, cookie: "c")
        #expect(Stub.requests.last?.method == "DELETE" && Stub.requests.last?.csrf == "t0k")

        client = stubbed(status: 200, answer: issued)
        _ = try await client.reissueDevice(7, mode: "vpn_only", cookie: "c")
        #expect(Stub.requests.last?.path == "/api/devices/7/reissue")
        #expect(Stub.requests.last?.body == #"{"mode":"vpn_only"}"#)
    }

    @Test func blockerChoicesAreReadAndWritten() async throws {
        let client = stubbed(status: 200, answer: #"{"installed":true,"count":7,"updatedAt":"2026-12-17T03:12:00Z","pending":true,"failed":false,"allow":["shop.example"],"lists":[{"id":"urlhaus","name":"URLhaus","enabled":false}]}"#)
        let state: BlockerState = try await client.get("blocker", cookie: "c")
        #expect(state.installed && state.pending && !state.failed && state.count == 7 && state.updatedAt != nil)
        #expect(state.allow == ["shop.example"] && state.lists.map(\.enabled) == [false])
        try await client.saveBlocker(allow: ["a.example"], disabled: ["urlhaus"], cookie: "c")
        #expect(Stub.requests.last?.method == "PUT" && Stub.requests.last?.path == "/api/blocker")
        let body = try JSONDecoder().decode([String: [String]].self, from: Data((Stub.requests.last?.body ?? "").utf8))
        #expect(body == ["allow": ["a.example"], "disabled": ["urlhaus"]])
        try await client.refreshBlocker(cookie: "c")
        #expect(Stub.requests.last?.method == "POST" && Stub.requests.last?.path == "/api/blocker/refresh")
    }

    @Test func blockerIsPausedAndAskedAboutADomain() async throws {
        var client = stubbed(status: 200, answer: "{}")
        try await client.pauseBlocker(minutes: 10, cookie: "c")
        #expect(Stub.requests.last?.path == "/api/blocker/pause" && Stub.requests.last?.body == #"{"minutes":10}"#)

        client = stubbed(status: 200, answer: #"{"domain":"a.example","blocked":true,"rule":"example","lists":["URLhaus"],"allowed":false}"#)
        let result = try await client.checkBlocker("https://a.example/?q=1&x=2", cookie: "c")
        #expect(result.blocked && !result.allowed && result.rule == "example" && result.lists == ["URLhaus"])
        #expect(Stub.requests.last?.method == "GET" && Stub.requests.last?.path == "/api/blocker/check")
        #expect(checkPath("a b&c=1") == "blocker/check?domain=a%20b%26c%3D1")
    }

    @Test func serverPageWritesSettingsPasswordAndSessions() async throws {
        var client = stubbed(status: 200, answer: #"{"endpoint":"a:1","dns":["1.1.1.1"],"mtu":0,"theme":"system","version":"v","network":{"ipv4":"10.66.0.0/24","ipv6":"fd::/64"}}"#)
        let saved = try await client.saveNetwork(endpoint: "a:1", dns: ["1.1.1.1"], mtu: 0, cookie: "c")
        #expect(saved.network.ipv4 == "10.66.0.0/24" && saved.dns == ["1.1.1.1"])
        #expect(Stub.requests.last?.method == "PATCH" && Stub.requests.last?.path == "/api/settings")

        client = stubbed(status: 204)
        try await client.changePassword(current: "old", new: "new", cookie: "c")
        #expect(Stub.requests.last?.method == "PUT" && Stub.requests.last?.path == "/api/auth/password")
        try await client.logout(everywhere: false, cookie: "c")
        #expect(Stub.requests.last?.path == "/api/auth/logout" && Stub.requests.last?.csrf == "t0k")
        try await client.logout(everywhere: true, cookie: "c")
        #expect(Stub.requests.last?.path == "/api/auth/logout-all")
    }

    @Test func passesOnTheServersMessage() async {
        let client = stubbed(status: 409, answer: #"{"error":{"code":"device_name_taken","message":"Vergeben."}}"#)
        await #expect(throws: PanelError.server("Vergeben.")) {
            try await client.createDevice(name: "x", kind: "phone", mode: "full", cookie: "c")
        }
    }
}
