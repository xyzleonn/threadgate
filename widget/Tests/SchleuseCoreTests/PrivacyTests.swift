import Testing

@testable import SchleuseCore

@Test func hiddenValuesRevealNeitherContentNorLength() {
    #expect(masked("203.0.113.7:51820", hidden: true) == "••••••")
    #expect(masked("10.66.0.2", hidden: true) == "••••••")
    #expect(masked("10.66.0.2", hidden: false) == "10.66.0.2")
}
