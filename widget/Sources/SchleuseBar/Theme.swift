import AppKit
import SwiftUI

extension EnvironmentValues {
    /// Set on the window: addresses are shown as dots.
    @Entry var hideSensitive = false
}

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
    static let backgroundTop = dynamic(rgb(0xF5F9FF), rgb(0x0E1521))
    static let backgroundBottom = dynamic(rgb(0xEDF2FB), rgb(0x0A0E16))
    static let glass = dynamic(rgb(0xFFFFFF, 0.70), rgb(0xFFFFFF, 0.06))
    static let solid = dynamic(rgb(0xFFFFFF), rgb(0x1B2333))
    static let border = dynamic(rgb(0xFFFFFF, 0.80), rgb(0xFFFFFF, 0.10))
    static let text = dynamic(rgb(0x111827), rgb(0xF1F5F9))
    static let secondary = dynamic(rgb(0x526077), rgb(0xAAB9D0))
    static let accent = dynamic(rgb(0x3478F6), rgb(0x4C8DFF))
    static let accentText = dynamic(rgb(0x1D5ED8), rgb(0x6EA3FF))
    static let success = dynamic(rgb(0x087849), rgb(0x4ADE80))
    static let warning = dynamic(rgb(0x895100), rgb(0xE8BA5C))
    static let danger = dynamic(rgb(0xB42240), rgb(0xFF95A4))
}

/// One pane of glass. Solid with "Reduce Transparency", outlined with
/// "Increase Contrast".
struct Card: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var contrast
    @Environment(\.colorScheme) private var scheme
    var radius: CGFloat = 18
    /// In the menu the system glass shows through; no fill of our own.
    var inMenu = false

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        if inMenu && !reduceTransparency {
            content
                .glassEffect(.regular, in: shape)
                .overlay(shape.strokeBorder(Theme.secondary, lineWidth: contrast == .increased ? 1 : 0))
        } else {
            filled(content, shape)
        }
    }

    private func filled(_ content: Content, _ shape: RoundedRectangle) -> some View {
        content
            .background(reduceTransparency ? Theme.solid : Theme.glass, in: shape)
            .overlay(shape.strokeBorder(contrast == .increased ? Theme.secondary : Theme.border))
            .shadow(color: .black.opacity(scheme == .dark ? 0 : 0.045), radius: 10, y: 5)
    }
}

extension View {
    func card(radius: CGFloat = 18, inMenu: Bool = false) -> some View {
        modifier(Card(radius: radius, inMenu: inMenu))
    }
}

struct Backdrop: View {
    var body: some View {
        LinearGradient(
            colors: [Theme.backgroundTop, Theme.backgroundBottom], startPoint: .top, endPoint: .bottom
        )
        .overlay {
            RadialGradient(colors: [Theme.accent.opacity(0.13), .clear], center: .init(x: 0.5, y: 0.28),
                           startRadius: 0, endRadius: 390)
        }
        .ignoresSafeArea()
    }
}

struct ControlFeedback: ButtonStyle {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.isEnabled) private var enabled
    @State private var hovered = false

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .opacity(enabled ? (configuration.isPressed ? 0.72 : 1) : 0.48)
            .background(Theme.accent.opacity(hovered && enabled ? 0.09 : 0), in: Capsule())
            .scaleEffect(configuration.isPressed && !reduceMotion ? 0.97 : 1)
            .animation(reduceMotion ? nil : .easeOut(duration: 0.16), value: configuration.isPressed)
            .onHover { hovered = $0 }
    }
}

/// Secondary actions: the tinted capsule of the selected tab, so that they
/// do not compete with the one prominent button of a screen.
struct SoftButton: ButtonStyle {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.callout.weight(.medium))
            .foregroundStyle(Theme.accentText)
            .padding(.horizontal, 14)
            .frame(minHeight: 30)
            .background(Theme.accent.opacity(configuration.isPressed ? 0.22 : 0.14), in: Capsule())
            .contentShape(Capsule())
            .opacity(enabled ? 1 : 0.48)
            .scaleEffect(configuration.isPressed && !reduceMotion ? 0.97 : 1)
            .animation(reduceMotion ? nil : .easeOut(duration: 0.16), value: configuration.isPressed)
    }
}

struct RowIcon: View {
    let name: String
    var color = Theme.accentText

    var body: some View {
        Image(systemName: name)
            .font(.system(size: 18, weight: .medium))
            .foregroundStyle(color)
            .frame(width: 40, height: 40)
            .background(color.opacity(0.10), in: .rect(cornerRadius: 12))
            .accessibilityHidden(true)
    }
}
