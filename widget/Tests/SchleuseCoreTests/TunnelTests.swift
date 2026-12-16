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
