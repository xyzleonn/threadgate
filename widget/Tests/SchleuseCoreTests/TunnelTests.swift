import Testing

@testable import SchleuseCore

@Test func parsesScutilStates() {
    #expect(TunnelState.parse("Connected\nExtended Status <dictionary> {}") == .connected)
    #expect(TunnelState.parse("Disconnected\n") == .disconnected)
    #expect(TunnelState.parse("Connecting") == .connecting)
    #expect(TunnelState.parse("No service") == .missing)
    #expect(TunnelState.parse("") == .missing)
}

@Test func computesRatesAcrossACounterWrap() {
    let old = Counters(down: UInt32.max - 99, up: 10)
    let new = Counters(down: 900, up: 2010)
    let rates = Rates.between(old, new, seconds: 2)
    #expect(rates.down == 500)
    #expect(rates.up == 1000)
    #expect(Rates.between(old, new, seconds: 0) == .zero)
}

@Test func formatsForGerman() {
    #expect(formatRate(0) == "0 B/s")
    #expect(formatRate(72_500) == "72,5 KB/s")
    #expect(formatRate(136_000) == "136 KB/s")
    #expect(formatDuration(65) == "1:05")
    #expect(formatDuration(3_725) == "1:02:05")
}

@Test func boundedCommands() {
    #expect(commandOutput("/usr/bin/true", []) == "")
    #expect(commandOutput("/usr/bin/false", []) == nil)
    let start = ContinuousClock.now
    #expect(commandOutput("/bin/sleep", ["5"], timeout: .milliseconds(100)) == nil)
    #expect(start.duration(to: .now) < .seconds(3))
}

@Test func identifiesOnlyTheNamedTunnel() {
    #expect(tunnelInterface("InterfaceName : utun8\n InterfaceName : utun8") == "utun8")
    #expect(tunnelInterface("InterfaceName : en0") == nil)
    #expect(tunnelInterface("InterfaceName : utun1\nInterfaceName : utun2") == nil)
    #expect(tunnelInterface("Connected") == nil)
}

@Test func counterResetDoesNotSpike() {
    #expect(Rates.between(Counters(down: 50000, up: 10000), Counters(down: 5, up: 0), seconds: 1) == .zero)
}

@Test func trafficPulseFiltersIdleAndSmallProbes() {
    #expect(!Rates.zero.hasVisibleActivity)
    #expect(!Rates(down: 700, up: 300).hasVisibleActivity)
    #expect(Rates(down: 4000, up: 96).hasVisibleActivity)
}
