/// Tracks an interruption only after the app has verified a connection.
public struct ConnectionAlerts {
    public enum Event: Equatable { case interrupted, recovered }
    public static let delay: Duration = .seconds(8)

    private enum State { case idle, verified, waiting, notified }
    private var state = State.idle

    public init() {}

    public mutating func reset() { state = .idle }

    public mutating func update(verified: Bool) -> Event? {
        if verified {
            let notify = state == .notified
            state = .verified
            return notify ? .recovered : nil
        }
        if state == .verified { state = .waiting }
        return nil
    }

    public var isWaiting: Bool { state == .waiting }

    public mutating func deadlineReached() -> Event? {
        guard isWaiting else { return nil }
        state = .notified
        return .interrupted
    }
}
