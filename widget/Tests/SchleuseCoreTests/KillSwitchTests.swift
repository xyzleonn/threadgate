import Testing

@testable import SchleuseCore

@Test func armsOnlyWithATunnelAndNeverDisarmsOnItsOwn() {
    #expect(KillSwitch.correction(wanted: true, state: .connected, active: false) == .on)
    // After a restart without a tunnel nothing is blocked.
    #expect(KillSwitch.correction(wanted: true, state: .disconnected, active: false) == nil)
    // A lost tunnel keeps the block.
    #expect(KillSwitch.correction(wanted: true, state: .disconnected, active: true) == nil)
    #expect(KillSwitch.correction(wanted: false, state: .disconnected, active: true) == .off)
}

@Test func requiresSuccessfulCommandAndMatchingStatus() {
    for wanted in [true, false] {
        #expect(KillSwitch.verify(wanted, completed: true, actual: wanted).succeeded)
        #expect(!KillSwitch.verify(wanted, completed: false, actual: wanted).succeeded)
        #expect(!KillSwitch.verify(wanted, completed: true, actual: !wanted).succeeded)
        #expect(!KillSwitch.verify(wanted, completed: true, actual: nil).succeeded)
    }
}
