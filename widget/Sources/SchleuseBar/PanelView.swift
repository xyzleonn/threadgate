import AppKit
import SchleuseCore
import SwiftUI

struct PanelView: View {
    @Bindable var model: Model
    @Environment(\.openWindow) private var openWindow
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let style = PhaseStyle(model.phase)
        VStack(alignment: .leading, spacing: 10) {
            header(style)
            if let error = model.operationError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            if let error = model.killError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            if model.blocked {
                HStack {
                    Text("Internet durch Kill Switch gesperrt.")
                        .font(.callout).foregroundStyle(Theme.danger)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer()
                    Button("Aufheben", action: model.liftBlock).buttonStyle(SoftButton()).disabled(model.busy)
                }
            }
            if model.phase != .missing {
                VStack(spacing: 0) {
                    HStack(spacing: 0) {
                        rate("Download", "arrow.down", model.rates?.down)
                        rate("Upload", "arrow.up", model.rates?.up)
                    }
                    if model.trafficThread {
                        TrafficThread(pulse: model.trafficPulse, rates: model.panelAvailable ? model.rates : nil)
                            .padding(.horizontal, 12)
                    }
                    Divider().padding(.horizontal, 12)
                    killRow
                }
                .card(radius: 14, inMenu: true)
            }
            VStack(alignment: .leading, spacing: 0) {
                DiagnosticsView(model: model, inMenu: true)
                Divider().padding(.horizontal, 8).padding(.vertical, 4)
                Button {
                    openWindow(id: "main")
                    NSApp.activate()
                } label: {
                    MenuLabel(title: "Threadgate öffnen", icon: "macwindow", shortcut: "⌘O")
                }
                .keyboardShortcut("o")
                Button {
                    Delegate.quit()
                } label: {
                    MenuLabel(title: "Ganz beenden", icon: "power", shortcut: "⌘Q")
                }
                .keyboardShortcut("q")
            }
            .buttonStyle(MenuRow())
        }
        .padding(12)
        .frame(width: 304)
        .tint(Theme.accent)
    }

    private func header(_ style: PhaseStyle) -> some View {
        HStack(spacing: 10) {
            Image(nsImage: model.phase.menuMark.image)
                .renderingMode(.template)
                .resizable()
                .frame(width: 24, height: 20)
                .foregroundStyle(model.phase == .disconnected ? Theme.secondary : style.colour)
                .frame(width: 36, height: 36)
                .glassEffect(.regular.tint(style.colour.opacity(0.22)), in: .circle)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text(style.title).font(.headline).foregroundStyle(Theme.text)
                subtitle(style).font(.caption).foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .accessibilityElement(children: .combine)
            Spacer(minLength: 8)
            Toggle("VPN", isOn: Binding(
                get: { model.state == .connected || model.state == .connecting },
                set: { _ in model.toggle() }))
                .toggleStyle(.switch)
                .labelsHidden()
                .disabled(model.phase == .missing || model.quitting || model.busy
                    || model.state == .connecting || model.state == .disconnecting)
                .help(model.shortcutAvailable ? "Tastenkürzel: ⌃⌥V" : "Tastenkürzel nicht verfügbar")
                .accessibilityLabel(style.action)
                .accessibilityValue(style.title)
        }
        .padding(.horizontal, 4)
        .animation(reduceMotion ? nil : .smooth(duration: 0.3), value: style.title)
    }

    @ViewBuilder private func subtitle(_ style: PhaseStyle) -> some View {
        if case .secured(let ms) = model.phase, let since = model.since {
            TimelineView(.periodic(from: since, by: 1)) { context in
                Text("\(ms) ms · seit \(formatDuration(context.date.timeIntervalSince(since)))")
                    .monospacedDigit()
            }
        } else {
            Text(style.hint)
        }
    }

    private var killRow: some View {
        HStack(spacing: 8) {
            Image(systemName: model.killActive ? "lock.fill" : "lock.open")
                .foregroundStyle(model.killActive ? Theme.success : Theme.secondary)
                .frame(width: 16)
                .accessibilityHidden(true)
            Text("Kill Switch").font(.callout).foregroundStyle(Theme.text)
            Spacer()
            Toggle("Kill Switch", isOn: $model.killSwitch)
                .toggleStyle(.switch)
                .controlSize(.mini)
                .labelsHidden()
                .disabled(!model.killInstalled || model.busy || model.quitting)
        }
        .padding(12)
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
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .accessibilityElement(children: .combine)
    }
}

struct MenuLabel: View {
    let title: String
    let icon: String
    var shortcut = ""

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: icon).frame(width: 16).foregroundStyle(Theme.secondary).accessibilityHidden(true)
            Text(title)
            Spacer()
            Text(shortcut).foregroundStyle(Theme.secondary).accessibilityHidden(true)
        }
    }
}

/// A plain menu line that lights up under the pointer.
struct MenuRow: ButtonStyle {
    @Environment(\.isEnabled) private var enabled
    @State private var hovered = false

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.callout)
            .foregroundStyle(Theme.text)
            .padding(.horizontal, 8)
            .frame(maxWidth: .infinity, minHeight: 28, alignment: .leading)
            .background(
                Color.primary.opacity(!enabled ? 0 : configuration.isPressed ? 0.14 : hovered ? 0.08 : 0),
                in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .contentShape(.rect)
            .opacity(enabled ? 1 : 0.5)
            .onHover { hovered = $0 }
    }
}

private struct TrafficThread: View {
    let pulse: Int
    let rates: Rates?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var glints: [UUID] = []

    var body: some View {
        GeometryReader { proxy in
            if let rates, !reduceMotion {
                ForEach(glints, id: \.self) { id in
                    TrafficGlint(width: proxy.size.width) {
                        glints.removeAll { $0 == id }
                    }
                }
                Color.clear
                    .task(id: pulse) {
                        guard rates.hasVisibleActivity else { return }
                        glints.append(UUID())
                        if rates.down + rates.up >= 1_000_000 {
                            try? await Task.sleep(for: .milliseconds(500))
                            guard !Task.isCancelled else { return }
                            glints.append(UUID())
                        }
                    }
                    .onDisappear { glints.removeAll() }
            }
        }
        .frame(height: 2)
        .clipped()
        .accessibilityHidden(true)
    }
}

private struct TrafficGlint: View {
    let width: CGFloat
    let finished: () -> Void
    @State private var crossed = false

    var body: some View {
        let length = width * 0.26
        let accent = Theme.accentText
        Capsule()
            .fill(LinearGradient(colors: [.clear, accent.opacity(0.16), accent.opacity(0.72),
                                          accent.opacity(0.16), .clear],
                                 startPoint: .leading, endPoint: .trailing))
            .frame(width: length, height: 2)
            .offset(x: crossed ? width : -length)
            .onAppear {
                withAnimation(.linear(duration: 1.5)) {
                    crossed = true
                } completion: {
                    finished()
                }
            }
    }
}
