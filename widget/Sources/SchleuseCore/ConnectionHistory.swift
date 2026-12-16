import Foundation

public struct ConnectionHistory {
    public enum Event: Equatable {
        case sleep, wake, networkChanged
        case status(TunnelState, verified: Bool)
    }

    public struct Entry: Identifiable {
        public let id = UUID()
        public let date: Date
        public let event: Event
    }

    public private(set) var entries: [Entry] = []
    private var lastStatus: Event?

    public init() {}

    public mutating func record(_ event: Event, at date: Date = Date()) {
        if case .status = event {
            guard lastStatus != event else { return }
            lastStatus = event
        }
        entries.insert(Entry(date: date, event: event), at: 0)
        if entries.count > 30 { entries.removeLast() }
    }
}
