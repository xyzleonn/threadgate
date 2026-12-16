import AppKit
import SwiftUI

private func rgb(_ hex: Int, _ alpha: Double = 1) -> NSColor {
    NSColor(
        srgbRed: Double(hex >> 16 & 255) / 255, green: Double(hex >> 8 & 255) / 255,
        blue: Double(hex & 255) / 255, alpha: alpha)
}

private func dynamic(_ light: NSColor, _ dark: NSColor) -> Color {
    Color(nsColor: NSColor(name: nil) { $0.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? dark : light })
}

/// Semantic colours. Text uses darker variants in light mode, so that it
/// stays readable (WCAG AA); the brighter ones are for fills and glows.
enum Theme {
    static let backgroundTop = dynamic(rgb(0xE8F4FD), rgb(0x0B0F17))
    static let backgroundBottom = dynamic(rgb(0xF3F5FC), rgb(0x121826))
    static let glass = dynamic(rgb(0xFFFFFF, 0.70), rgb(0xFFFFFF, 0.06))
    static let solid = dynamic(rgb(0xFFFFFF), rgb(0x1B2333))
    static let border = dynamic(rgb(0xFFFFFF, 0.80), rgb(0xFFFFFF, 0.10))
    static let text = dynamic(rgb(0x111827), rgb(0xF1F5F9))
    static let secondary = dynamic(rgb(0x526077), rgb(0x94A3B8))
    static let accent = dynamic(rgb(0x3478F6), rgb(0x4C8DFF))
    static let accentText = dynamic(rgb(0x1D5ED8), rgb(0x6EA3FF))
    static let success = dynamic(rgb(0x34A853), rgb(0x4ADE80))
    static let warning = dynamic(rgb(0xD99A06), rgb(0xE8BA5C))
    static let danger = dynamic(rgb(0xE0465A), rgb(0xFF6B7D))
}

/// One pane of glass. Solid with "Reduce Transparency", outlined with
/// "Increase Contrast".
struct Card: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var contrast
    @Environment(\.colorScheme) private var scheme
    var radius: CGFloat = 20

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        content
            .background(reduceTransparency ? Theme.solid : Theme.glass, in: shape)
            .overlay(shape.strokeBorder(contrast == .increased ? Theme.secondary : Theme.border))
            .shadow(color: .black.opacity(scheme == .dark ? 0 : 0.06), radius: 14, y: 8)
    }
}

extension View {
    func card(radius: CGFloat = 20) -> some View { modifier(Card(radius: radius)) }
}

struct Backdrop: View {
    var body: some View {
        LinearGradient(
            colors: [Theme.backgroundTop, Theme.backgroundBottom], startPoint: .top, endPoint: .bottom
        )
        .ignoresSafeArea()
    }
}

extension EnvironmentValues {
    @Entry var motion: Animation = .spring(duration: 0.32, bounce: 0.18)
}
