/// What a screenshot or an onlooker must not see. The dots have a fixed
/// length, so that they do not hint at the value behind them.
public func masked(_ value: String, hidden: Bool) -> String {
    hidden ? "••••••" : value
}
