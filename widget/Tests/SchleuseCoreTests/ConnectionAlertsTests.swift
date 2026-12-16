import Testing
@testable import SchleuseCore

@Test func alertsOnlyAfterAVerifiedConnectionAndDelay() {
    var alerts = ConnectionAlerts()
    #expect(alerts.update(verified: false) == nil)
    #expect(alerts.deadlineReached() == nil)
    #expect(alerts.update(verified: true) == nil)
    #expect(alerts.update(verified: false) == nil)
    #expect(alerts.isWaiting)
    #expect(alerts.update(verified: true) == nil)
    #expect(alerts.deadlineReached() == nil)
    #expect(alerts.update(verified: false) == nil)
    #expect(alerts.deadlineReached() == .interrupted)
    #expect(alerts.deadlineReached() == nil)
    #expect(alerts.update(verified: true) == .recovered)
    #expect(alerts.update(verified: true) == nil)
    alerts.reset()
    #expect(alerts.update(verified: false) == nil)
    #expect(!alerts.isWaiting)
}
