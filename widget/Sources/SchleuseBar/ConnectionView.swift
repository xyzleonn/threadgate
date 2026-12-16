import AppKit
import SchleuseCore
import SwiftUI

struct ConnectionView: View {
    let model: Model

    var body: some View {
        let style = PhaseStyle(model.phase)
        ScrollView {
            VStack(spacing: 16) {
                header(style)
                if let error = model.operationError {
                    Text(error).font(.callout).foregroundStyle(Theme.danger)
                }
                if model.blocked { blockedNotice }
                Orb(phase: model.phase, action: model.toggle).disabled(model.busy).padding(.vertical, 8)
                VStack(spacing: 6) {
                    Text(style.title).font(.title.weight(.bold)).foregroundStyle(Theme.text)
                    Text(style.hint)
                        .multilineTextAlignment(.center)
                        .foregroundStyle(Theme.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                    duration
                }
                .accessibilityElement(children: .combine)
                server
                HStack(spacing: 12) {
                    stat("Download", "arrow.down", model.rates.map { formatRate($0.down) } ?? "–")
                    stat("Upload", "arrow.up", model.rates.map { formatRate($0.up) } ?? "–")
                    address
                }
                killCard
            }
            .padding(.horizontal, 40)
            .padding(.bottom, 32)
            .frame(maxWidth: 760)
            .frame(maxWidth: .infinity)
        }
    }

    private func header(_ style: PhaseStyle) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text("Verbindung").font(.title2.weight(.semibold)).foregroundStyle(Theme.text)
                Text("WireGuard-Tunnel zu deinem Server").foregroundStyle(Theme.secondary)
            }
            Spacer()
            HStack(spacing: 8) {
                Circle().fill(style.colour).frame(width: 9, height: 9)
                Text(style.pill).font(.callout.weight(.medium)).foregroundStyle(Theme.text)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 9)
            .card(radius: 18)
            .accessibilityElement(children: .combine)
        }
        .padding(.top, 8)
    }

    @ViewBuilder private var duration: some View {
        if let since = model.since {
            TimelineView(.periodic(from: since, by: 1)) { context in
                Text(formatDuration(context.date.timeIntervalSince(since)))
                    .monospacedDigit()
                    .foregroundStyle(Theme.secondary)
                    .help("Seit die App den Tunnel verbunden sieht")
            }
        }
    }

    private var blockedNotice: some View {
        HStack(spacing: 12) {
            Image(systemName: "hand.raised.fill").foregroundStyle(Theme.warning).accessibilityHidden(true)
            Text("Der Kill Switch sperrt dein Internet, bis der Tunnel wieder steht.")
                .foregroundStyle(Theme.text)
                .fixedSize(horizontal: false, vertical: true)
            Spacer()
            Button("Sperre aufheben", action: model.liftBlock).buttonStyle(.glass)
        }
        .padding(14)
        .card()
    }

    private var killCard: some View {
        HStack(spacing: 14) {
            Image(systemName: "lock.fill")
                .font(.title2)
                .foregroundStyle(Theme.danger)
                .frame(width: 44, height: 44)
                .background(Theme.danger.opacity(0.12), in: .rect(cornerRadius: 12))
                .accessibilityHidden(true)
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
                .disabled(!model.killInstalled || model.busy)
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
        HStack(spacing: 14) {
            Image(systemName: "server.rack")
                .font(.title2)
                .foregroundStyle(Theme.accentText)
                .frame(width: 44, height: 44)
                .background(Theme.accent.opacity(0.12), in: .rect(cornerRadius: 12))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text("Dein Server").font(.headline).foregroundStyle(Theme.text)
                Text(model.endpoint ?? "Adresse unbekannt")
                    .foregroundStyle(Theme.secondary)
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
        .card()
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
                .contentTransition(.numericText())
                .foregroundStyle(Theme.text)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .card()
        .accessibilityElement(children: .combine)
    }

    /// The address inside the tunnel. The public address is not looked up:
    /// that would mean asking a third party.
    private var address: some View {
        let ip = model.isUp ? model.sample?.address : nil
        return VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(model.isUp ? "VPN-IP" : "Deine IP").font(.callout).foregroundStyle(Theme.secondary)
                Spacer()
                if let ip { CopyButton(value: ip) }
            }
            Text(ip ?? "–")
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .foregroundStyle(Theme.text)
                .textSelection(.enabled)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .card()
    }
}

private struct CopyButton: View {
    let value: String
    @State private var copied = false

    var body: some View {
        Button(copied ? "Kopiert" : "Kopieren") {
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(value, forType: .string)
            copied = true
            Task {
                try? await Task.sleep(for: .seconds(2))
                copied = false
            }
        }
        .buttonStyle(.plain)
        .font(.callout.weight(.medium))
        .foregroundStyle(Theme.accentText)
        .accessibilityLabel("IP-Adresse kopieren")
    }
}
