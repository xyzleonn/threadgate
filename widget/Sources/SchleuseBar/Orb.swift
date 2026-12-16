import SchleuseCore
import SwiftUI

/// What each phase looks and reads like, shared by window and menu.
struct PhaseStyle {
    let title: String
    let hint: String
    let pill: String
    let colour: Color

    init(_ phase: ConnectionPhase) {
        (title, hint, pill, colour) =
            switch phase {
            case .missing: ("Kein Tunnel", "Importiere den Tunnel in die WireGuard-App.", "Fehlt", Theme.danger)
            case .disconnected: ("Getrennt", "Klicke den Knopf, um dich zu verbinden.", "Getrennt", Theme.secondary)
            case .connecting: ("Verbinde …", "Der Tunnel wird aufgebaut.", "Verbindet", Theme.accent)
            case .checking: ("Prüfe …", "Warte auf Antwort vom Server.", "Prüft", Theme.accent)
            case .secured: ("Verbunden", "Dein Server antwortet durch den Tunnel.", "Verbunden", Theme.success)
            case .unreachable: ("Verbindung ungeprüft", "Der Tunnel ist an. Der Netzwerkpfad oder die Serverantwort konnte nicht bestätigt werden.", "Ungeprüft", Theme.warning)
            case .disconnecting: ("Trenne …", "Der Tunnel wird abgebaut.", "Trennt", Theme.accent)
            case .failed: ("Verbindung fehlgeschlagen", "Prüfe dein Netz und die WireGuard-App, dann versuch es erneut.", "Fehler", Theme.danger)
            }
    }
}

struct Orb: View {
    let phase: ConnectionPhase
    let action: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var busy: Bool { phase == .connecting || phase == .disconnecting || phase == .checking }
    private var up: Bool {
        switch phase {
        case .secured, .unreachable, .checking: true
        default: false
        }
    }

    var body: some View {
        let style = PhaseStyle(phase)
        ZStack {
            Circle()
                .fill(Theme.glass)
                .overlay(Circle().strokeBorder(Theme.border))
                .frame(width: 228, height: 228)
            ring(style.colour)
            Button(action: action) {
                Image(systemName: phase == .failed ? "arrow.clockwise" : "power")
                    .font(.system(size: 46, weight: .medium))
                    .foregroundStyle(up || phase == .failed ? style.colour : Theme.text)
                    .frame(width: 172, height: 172)
                    .contentShape(Circle())
            }
            .buttonStyle(Press())
            .glassEffect(.regular.interactive(), in: .circle)
            .disabled(phase == .connecting || phase == .disconnecting || phase == .missing)
            .keyboardShortcut(.defaultAction)
            .accessibilityLabel(up ? "Trennen" : "Verbinden")
            .accessibilityValue(style.title)
        }
        .shadow(color: phase == .disconnected ? .black.opacity(0.08) : style.colour.opacity(0.35), radius: 34, y: 6)
    }

    @ViewBuilder private func ring(_ colour: Color) -> some View {
        if busy && !reduceMotion {
            TimelineView(.animation) { context in
                let turn = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 1.4) / 1.4
                Circle()
                    .strokeBorder(
                        AngularGradient(colors: [Theme.accent.opacity(0), Theme.accent], center: .center),
                        lineWidth: 4
                    )
                    .rotationEffect(.degrees(turn * 360))
            }
            .frame(width: 228, height: 228)
        } else if phase != .disconnected && phase != .missing {
            Circle().strokeBorder(colour.opacity(0.7), lineWidth: 3).frame(width: 228, height: 228)
        }
    }
}

private struct Press: ButtonStyle {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed && !reduceMotion ? 0.95 : 1)
            .animation(.spring(duration: 0.25, bounce: 0.35), value: configuration.isPressed)
    }
}
