import AppKit
import SchleuseCore
import SwiftUI

struct PanelView: View {
    @Bindable var model: Model
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        let style = PhaseStyle(model.phase)
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Circle().fill(style.colour).frame(width: 9, height: 9)
                Text(style.title).font(.title3.weight(.semibold)).foregroundStyle(Theme.text)
                Spacer()
                if let since = model.since {
                    TimelineView(.periodic(from: since, by: 1)) { context in
                        Text(formatDuration(context.date.timeIntervalSince(since)))
                            .monospacedDigit()
                            .foregroundStyle(Theme.secondary)
                    }
                }
            }
            .accessibilityElement(children: .combine)
            if model.phase == .missing || model.phase == .unreachable || model.phase == .failed {
                Text(style.hint)
                    .font(.callout)
                    .foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let error = model.operationError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            if let error = model.killError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            if model.blocked {
                Text("Kill Switch: Internet gesperrt.").font(.callout).foregroundStyle(Theme.danger)
                Button("Sperre aufheben", action: model.liftBlock).buttonStyle(MenuAction()).disabled(model.busy)
            }
            if model.phase != .missing {
                HStack(spacing: 8) {
                    rate("Download", "arrow.down", model.rates?.down)
                    rate("Upload", "arrow.up", model.rates?.up)
                }
                if model.trafficThread {
                    TrafficThread(pulse: model.trafficPulse, active: model.panelAvailable)
                }
                Button(action: model.toggle) {
                    Text(style.action)
                        .font(.headline)
                        .foregroundStyle(.white)
                        .frame(maxWidth: .infinity, minHeight: 40)
                        .background(Color(red: 0.1, green: 0.32, blue: 0.76), in: Capsule())
                }
                .buttonStyle(ControlFeedback())
                .glassEffect(.regular.interactive(), in: .capsule)
                .accessibilityValue(style.title)
                .disabled(model.quitting || model.busy || model.state == .connecting || model.state == .disconnecting)
                .help(model.shortcutAvailable ? "Tastenkürzel: ⌃⌥V" : "Tastenkürzel nicht verfügbar")
            }
            DiagnosticsView(model: model)
            HStack {
                Button("Fenster öffnen") {
                    openWindow(id: "main")
                    NSApp.activate()
                }
                Spacer()
                Button("Beenden") { NSApp.terminate(nil) }
            }
            .buttonStyle(MenuAction())
        }
        .padding(16)
        .frame(width: 316)
        .background(Backdrop())
        .tint(Theme.accentText)
    }

    private func rate(_ label: String, _ icon: String, _ value: Double?) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Label(label, systemImage: icon).font(.caption).foregroundStyle(Theme.secondary)
            Text(value.map(formatRate) ?? "–")
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .lineLimit(1).minimumScaleFactor(0.8)
                .foregroundStyle(Theme.text)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(10)
        .card(radius: 16)
    }
}

private struct MenuAction: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .foregroundStyle(Theme.text)
            .padding(.horizontal, 12)
            .frame(minHeight: 32)
            .background(configuration.isPressed ? Theme.accent.opacity(0.20) : Theme.glass, in: Capsule())
            .glassEffect(.regular.interactive(), in: .capsule)
    }
}

private struct TrafficThread: View {
    let pulse: Int
    let active: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        Capsule()
            .fill(Theme.secondary.opacity(0.18))
            .overlay {
                if active && !reduceMotion {
                    Capsule()
                        .fill(LinearGradient(colors: [.clear, Theme.accentText, .clear],
                                             startPoint: .leading, endPoint: .trailing))
                        .keyframeAnimator(initialValue: 0.0, trigger: pulse) { view, opacity in
                            view.opacity(opacity)
                        } keyframes: { _ in
                            LinearKeyframe(1, duration: 0.07)
                            LinearKeyframe(0, duration: 0.23)
                        }
                }
            }
            .frame(height: 3)
            .accessibilityHidden(true)
    }
}
