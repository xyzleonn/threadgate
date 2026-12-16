import AppKit
import SchleuseCore
import SwiftUI

struct ConnectionView: View {
    let model: Model

    var body: some View {
        let style = PhaseStyle(model.phase)
        GeometryReader { area in
            // The large layout needs about 760 points; below that it would scroll
            // and cut off the connect button.
            let compact = area.size.height < 760
            ScrollView {
                VStack(spacing: compact ? 10 : 16) {
                    if let error = model.operationError {
                        Text(error).font(.callout).foregroundStyle(Theme.danger)
                    }
                    if model.blocked { blockedNotice }
                    Orb(phase: model.phase, action: model.toggle, compact: compact)
                        .disabled(model.busy)
                        .padding(.vertical, compact ? 4 : 16)
                    VStack(spacing: 6) {
                        HStack(spacing: 9) {
                            Circle().fill(style.colour).frame(width: 10, height: 10).accessibilityHidden(true)
                            Text(style.title).font(.system(size: 26, weight: .semibold, design: .rounded))
                                .foregroundStyle(Theme.text)
                        }
                        Text(style.hint).foregroundStyle(Theme.secondary)
                        duration.frame(height: 20)
                    }
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityElement(children: .combine)
                    .accessibilityAddTraits(.isHeader)
                    VStack(spacing: 0) {
                        server
                        Divider().padding(.horizontal, 16)
                        HStack(spacing: 0) {
                            stat("Download", "arrow.down", model.rates.map { formatRate($0.down) } ?? "–")
                            Divider().frame(height: 36)
                            stat("Upload", "arrow.up", model.rates.map { formatRate($0.up) } ?? "–")
                            Divider().frame(height: 36)
                            address
                        }
                    }
                    .card()
                    killCard
                    DiagnosticsView(model: model)
                        .padding(16)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .card()
                    HistoryView(history: model.history)
                }
                .padding(.vertical, compact ? 6 : 12)
                .frame(maxWidth: 680)
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 24)
            }
            .defaultScrollAnchor(.top)
        }
    }

    @ViewBuilder private var duration: some View {
        if let since = model.since {
            TimelineView(.periodic(from: since, by: 1)) { context in
                Text(formatDuration(context.date.timeIntervalSince(since)))
                    .monospacedDigit()
                    .foregroundStyle(Theme.secondary)
                    .help("Seit die App den Tunnel verbunden sieht")
                    .accessibilityLabel("Beobachtete Verbindungsdauer")
                    .accessibilityValue(formatDuration(context.date.timeIntervalSince(since)))
            }
        } else {
            Color.clear.frame(height: 20).accessibilityHidden(true)
        }
    }

    private var blockedNotice: some View {
        HStack(spacing: 12) {
            Image(systemName: "hand.raised.fill").foregroundStyle(Theme.warning).accessibilityHidden(true)
            Text("Der Kill Switch sperrt dein Internet, bis der Tunnel wieder steht.")
                .foregroundStyle(Theme.text)
                .fixedSize(horizontal: false, vertical: true)
            Spacer()
            Button("Sperre aufheben", action: model.liftBlock).buttonStyle(SoftButton()).disabled(model.busy)
        }
        .padding(16)
        .card()
    }

    private var killCard: some View {
        HStack(spacing: 12) {
            RowIcon(name: model.killActive ? "lock.fill" : "lock.open",
                    color: model.killError != nil ? Theme.danger : (model.killActive ? Theme.success : Theme.secondary))
            VStack(alignment: .leading, spacing: 2) {
                Text("Kill Switch").font(.headline).foregroundStyle(Theme.text)
                Text(killText)
                    .font(.callout)
                    .foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            Toggle("Kill Switch", isOn: Bindable(model).killSwitch)
                .toggleStyle(.switch)
                .labelsHidden()
                .accessibilityHint(killText)
                .disabled(!model.killInstalled || model.busy || model.quitting)
        }
        .padding(16)
        .card()
    }

    private var killText: String {
        if let error = model.killError { return error }
        if !model.killInstalled { return "Einmal installieren: sudo ./widget/killswitch/install.sh" }
        if model.killActive { return "Aktiv. Heimnetz, DHCP und der VPN-Endpunkt bleiben erreichbar." }
        if model.killSwitch && model.isUp { return "Sperre noch nicht bestätigt." }
        return model.killSwitch ? "Schaltet sich beim Verbinden ein." : "Aus. Bei einem Abbruch bleibt das Internet ungesperrt."
    }

    private var server: some View {
        HStack(spacing: 12) {
            RowIcon(name: "server.rack")
            VStack(alignment: .leading, spacing: 2) {
                Text("WireGuard-Server").font(.headline).foregroundStyle(Theme.text)
                Text(model.endpoint.map { masked($0, hidden: model.hideSensitive) } ?? "Adresse unbekannt")
                    .foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 2) {
                if case .secured(let ms) = model.phase {
                    Text("\(ms) ms").font(.headline).monospacedDigit().foregroundStyle(Theme.text)
                } else {
                    Text("–").font(.headline).foregroundStyle(Theme.text)
                }
                reply
            }
        }
        .padding(16)
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private var reply: some View {
        if let last = model.lastReply {
            TimelineView(.periodic(from: last, by: 1)) { context in
                Text("Antwort vor \(max(0, Int(context.date.timeIntervalSince(last)))) s")
                    .font(.caption)
                    .monospacedDigit()
                    .foregroundStyle(Theme.secondary)
            }
        } else {
            Text("Noch keine Antwort").font(.caption).foregroundStyle(Theme.secondary)
        }
    }

    private func stat(_ label: String, _ icon: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Label(label, systemImage: icon).font(.callout).foregroundStyle(Theme.secondary)
            Text(value)
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .lineLimit(1).minimumScaleFactor(0.8)
                .foregroundStyle(Theme.text)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
        .accessibilityElement(children: .combine)
    }

    /// The address inside the tunnel. The public address is not looked up:
    /// that would mean asking a third party.
    private var address: some View {
        let ip = model.isUp ? model.sample?.address : nil
        return VStack(alignment: .leading, spacing: 6) {
            HStack {
                Label("VPN-IP", systemImage: "network").font(.callout).foregroundStyle(Theme.secondary)
                Spacer()
                if let ip { CopyButton(value: ip) }
            }
            Text(ip.map { masked($0, hidden: model.hideSensitive) } ?? "–")
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .foregroundStyle(Theme.text)
                .textSelection(.enabled)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
    }
}

private struct CopyButton: View {
    let value: String
    @State private var copied = false

    var body: some View {
        Button(copied ? "Kopiert" : "Kopieren", systemImage: copied ? "checkmark" : "doc.on.doc") {
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(value, forType: .string)
            copied = true
            Task {
                try? await Task.sleep(for: .seconds(2))
                copied = false
            }
        }
        .labelStyle(.iconOnly)
        .buttonStyle(ControlFeedback())
        .help(copied ? "Kopiert" : "VPN-IP kopieren")
        .font(.callout.weight(.medium))
        .foregroundStyle(Theme.accentText)
        .accessibilityLabel(copied ? "IP-Adresse kopiert" : "IP-Adresse kopieren")
    }
}
