import SchleuseCore
import SwiftUI

/// What each phase looks and reads like, shared by window and menu.
struct PhaseStyle {
    let title: String
    let hint: String
    let colour: Color

    let action: String

    init(_ phase: ConnectionPhase) {
        action = switch phase {
        case .secured, .unreachable, .checking: "Trennen"
        case .disconnecting: "Trenne …"
        case .connecting: "Verbinde …"
        case .failed: "Erneut versuchen"
        default: "Verbinden"
        }
        (title, hint, colour) =
            switch phase {
            case .missing: ("Kein Tunnel", "Importiere den Tunnel in die WireGuard-App.", Theme.danger)
            case .disconnected: ("Getrennt", "Drücke den Einschaltknopf, um dich zu verbinden.", Theme.secondary)
            case .connecting: ("Verbinde …", "Der Tunnel wird aufgebaut.", Theme.accent)
            case .checking: ("Prüfe …", "Warte auf Antwort vom Server.", Theme.accent)
            case .secured: ("Verbunden", "Dein Server antwortet durch den Tunnel.", Theme.success)
            case .unreachable: ("Verbindung ungeprüft", "Der Tunnel ist aktiv. Die Serververbindung ist unbestätigt.", Theme.warning)
            case .disconnecting: ("Trenne …", "Der Tunnel wird abgebaut.", Theme.accent)
            case .failed: ("Verbindung fehlgeschlagen", "Prüfe dein Netz und die WireGuard-App, dann versuch es erneut.", Theme.danger)
            }
    }
}

struct Orb: View {
    let phase: ConnectionPhase
    let action: () -> Void
    let compact: Bool
    private var diameter: CGFloat { compact ? 136 : 196 }
    @FocusState private var focused: Bool
    @Environment(\.accessibilityReduceTransparency) private var opaque
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var busy: Bool { phase == .connecting || phase == .disconnecting || phase == .checking }
    var body: some View {
        let style = PhaseStyle(phase)
        let tint = phase == .disconnected ? Theme.accentText : style.colour
        ZStack {
            Circle()
                .fill(opaque ? Theme.solid : tint.opacity(0.06))
                .overlay(Circle().strokeBorder(tint.opacity(0.2)))
                .frame(width: diameter, height: diameter)
            ring(tint)
            Button(action: action) {
                Image(systemName: phase == .failed ? "arrow.clockwise" : "power")
                    .font(.system(size: compact ? 34 : 48, weight: .medium, design: .rounded))
                    .foregroundStyle(tint)
                    .frame(width: diameter - 32, height: diameter - 32)
                    .background(opaque ? Theme.solid : Theme.glass, in: Circle())
                    .overlay(Circle().strokeBorder(Theme.border, lineWidth: 1.5))
                    .contentShape(Circle())
            }
            .buttonStyle(ControlFeedback())
            .glassEffect(.regular.interactive(), in: .circle)
            .focused($focused)
            .overlay(Circle().strokeBorder(focused ? Theme.accentText : .clear, lineWidth: 3))
            .disabled(phase == .connecting || phase == .disconnecting || phase == .missing)
            .keyboardShortcut(.defaultAction)
            .accessibilityLabel(style.action)
            .accessibilityValue(style.title)
        }
        .shadow(color: tint.opacity(0.16), radius: 18, y: 6)
    }

    @ViewBuilder private func ring(_ colour: Color) -> some View {
        if busy && !reduceMotion {
            TimelineView(.animation(minimumInterval: 1.0 / 60)) { context in
                let turn = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 1.4) / 1.4
                Circle()
                    .strokeBorder(
                        AngularGradient(colors: [Theme.accent.opacity(0), Theme.accent], center: .center),
                        lineWidth: 3
                    )
                    .rotationEffect(.degrees(turn * 360))
            }
            .frame(width: diameter, height: diameter)
        } else if phase != .disconnected && phase != .missing {
            Circle().strokeBorder(colour.opacity(0.7), lineWidth: 2).frame(width: diameter, height: diameter)
        }
    }
}
