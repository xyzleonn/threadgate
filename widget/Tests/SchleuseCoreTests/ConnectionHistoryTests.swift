import Testing
@testable import SchleuseCore

@Test func historyKeepsRecentChangesWithoutRepeatingStatus() {
    var history = ConnectionHistory()
    let verified = ConnectionHistory.Event.status(.connected, verified: true)
    history.record(verified)
    history.record(verified)
    #expect(history.entries.count == 1)
    history.record(.sleep)
    history.record(.wake)
    history.record(.status(.connected, verified: false))
    history.record(verified)
    #expect(history.entries.count == 5)
    #expect(history.entries.first?.event == verified)
    for _ in 0..<40 { history.record(.networkChanged) }
    #expect(history.entries.count == 30)
    #expect(history.entries.allSatisfy { $0.event == .networkChanged })
}
