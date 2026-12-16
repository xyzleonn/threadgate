import Charts
import SchleuseCore
import SwiftUI

struct OverviewView: View {
    @Environment(\.hideSensitive) private var hideSensitive
    let model: Model
    let overview: PanelModel
    let manageDevices: () -> Void

    var body: some View {
        PanelGate(model: model, panel: overview) { page }
    }

    private var page: some View {
        ScrollView {
            VStack(spacing: 12) {
                head
                banners
                if let status = overview.status {
                    serverCard(status)
                    rateCard(status)
                }
                if !overview.devices.isEmpty { deviceCard }
                TrafficCard(overview: overview)
            }
            .padding(.vertical, 12)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 24)
        }
        .defaultScrollAnchor(.top)
    }

    private var tunnel: (title: String, pill: String, colour: Color) {
        guard overview.live, let status = overview.status else {
            return (overview.live ? "Wird geprüft …" : "Keine Verbindung", "Unbekannt", Theme.secondary)
        }
        return status.wireguard.up && status.checks.forwarding != "fail"
            ? ("Tunnel läuft", "Online", Theme.success) : ("Tunnel gestört", "Gestört", Theme.danger)
    }

    private var head: some View {
        HStack(alignment: .top) {
            VStack(alignment: .leading, spacing: 4) {
                Text(tunnel.title).font(.system(size: 26, weight: .semibold, design: .rounded))
                    .foregroundStyle(Theme.text)
                Text(summary).foregroundStyle(Theme.secondary)
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
            Spacer()
            HStack(spacing: 6) {
                Circle().fill(tunnel.colour).frame(width: 8, height: 8).accessibilityHidden(true)
                Text(tunnel.pill).font(.callout.weight(.semibold)).foregroundStyle(Theme.text)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 7)
            .card(radius: 20)
        }
    }

    private var summary: String {
        guard overview.live else { return "Die Werte sind nicht aktuell." }
        guard let count = overview.status?.devices else { return "Verbinde mit dem Server." }
        if count.total == 0 { return "Noch kein Gerät eingerichtet." }
        return "\(count.active) von \(count.total) \(count.total == 1 ? "Gerät" : "Geräten") aktiv."
    }

    @ViewBuilder private var banners: some View {
        if let status = overview.status {
            if !status.wireguard.up {
                banner("WireGuard antwortet nicht", "Prüfe auf dem Server „systemctl status wg-quick@wg0“.", Theme.danger)
            }
            if status.checks.forwarding == "fail" {
                banner("Weiterleitung ist aus", "Geräte erreichen das Internet nicht. Prüfe „sysctl net.ipv4.ip_forward“.", Theme.danger)
            }
            if status.checks.dns == "fail" {
                banner("DNS antwortet nicht", "Geräte verbinden sich, öffnen aber keine Seiten. Prüfe den Dienst „unbound“.", Theme.warning)
            }
        }
    }

    private func banner(_ title: String, _ text: String, _ colour: Color) -> some View {
        HStack(spacing: 12) {
            RowIcon(name: "exclamationmark.triangle", color: colour)
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.headline).foregroundStyle(Theme.text)
                Text(text).font(.callout).foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
        }
        .padding(16)
        .card()
    }

    private func serverCard(_ status: ServerStatus) -> some View {
        HStack(spacing: 12) {
            RowIcon(name: "server.rack")
            VStack(alignment: .leading, spacing: 2) {
                Text("Dein Server").font(.headline).foregroundStyle(Theme.text)
                Text(overview.endpoint.isEmpty ? "UDP-Port \(status.wireguard.listenPort)" : masked(overview.endpoint, hidden: hideSensitive))
                    .foregroundStyle(Theme.secondary)
                    .textSelection(.enabled)
            }
            Spacer()
            if overview.live {
                check("Weiterleitung", status.checks.forwarding)
                check("DNS", status.checks.dns)
            }
        }
        .padding(16)
        .card()
    }

    private func check(_ label: String, _ value: String) -> some View {
        VStack(alignment: .trailing, spacing: 2) {
            Text(label).font(.caption).foregroundStyle(Theme.secondary)
            Text(value == "ok" ? "in Ordnung" : value == "fail" ? "gestört" : "unbekannt")
                .font(.callout.weight(.medium))
                .foregroundStyle(value == "fail" ? Theme.danger : Theme.text)
        }
        .padding(.leading, 12)
        .accessibilityElement(children: .combine)
    }

    private func rateCard(_ status: ServerStatus) -> some View {
        HStack(spacing: 0) {
            // The server sends what the devices download.
            rate("Download", "arrow.down", status.txRate)
            Divider().frame(height: 36)
            rate("Upload", "arrow.up", status.rxRate)
            Divider().frame(height: 36)
            VStack(alignment: .leading, spacing: 4) {
                Text("Zusammen, live").font(.callout).foregroundStyle(Theme.secondary)
                Chart(Array(overview.samples.enumerated()), id: \.offset) { sample in
                    AreaMark(x: .value("Zeit", sample.offset + 60 - overview.samples.count),
                             y: .value("Rate", sample.element))
                        .foregroundStyle(Theme.accent.opacity(0.18))
                    LineMark(x: .value("Zeit", sample.offset + 60 - overview.samples.count),
                             y: .value("Rate", sample.element))
                        .foregroundStyle(Theme.accent)
                }
                .chartXScale(domain: 0...59)
                .chartXAxis(.hidden)
                .chartYAxis(.hidden)
                .frame(height: 30)
                .accessibilityLabel("Datenrate der letzten zwei Minuten")
            }
            .padding(16)
            .frame(maxWidth: .infinity)
        }
        .card()
    }

    private func rate(_ label: String, _ icon: String, _ value: Double) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Label(label, systemImage: icon).font(.callout).foregroundStyle(Theme.secondary)
            Text(overview.live ? formatRate(value) : "–")
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .lineLimit(1).minimumScaleFactor(0.8)
                .foregroundStyle(Theme.text)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
        .accessibilityElement(children: .combine)
    }

    private var deviceCard: some View {
        VStack(spacing: 0) {
            HStack {
                Text("Deine Geräte").font(.headline).foregroundStyle(Theme.text)
                Spacer()
                Button("Verwalten", action: manageDevices).buttonStyle(SoftButton())
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
            ForEach(overview.devices) { device in
                Divider().padding(.horizontal, 16)
                DeviceRow(device: device)
            }
        }
        .card()
    }
}

/// Shows a native page only when the server answers through the tunnel and
/// there is a session.
struct PanelGate<Content: View>: View {
    let model: Model
    let panel: PanelModel
    @ViewBuilder let content: Content

    var body: some View {
        if model.panelAvailable {
            session.task(id: model.generation) { await panel.run() }
        } else {
            ContentUnavailableView(
                model.isUp ? "Verbindung ungeprüft" : "Nicht verbunden", systemImage: "lock.open",
                description: Text("Die Seite öffnet sich, sobald dein Server über den VPN antwortet."))
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    @ViewBuilder private var session: some View {
        switch panel.access {
        case .checking: ProgressView("Lade …").frame(maxWidth: .infinity, maxHeight: .infinity)
        case .login: LoginForm(overview: panel)
        case .noAdmin:
            ContentUnavailableView(
                "Noch kein Konto", systemImage: "person.badge.key",
                description: Text("Leg es auf dem Server mit „schleuse admin init“ an."))
        case .ready: content
        }
    }
}

struct DeviceRow: View {
    @Environment(\.hideSensitive) private var hideSensitive
    let device: PanelDevice
    var edit: (() -> Void)?
    /// Keeps the columns in line when another row has a button.
    var reservesButton = false

    private var icon: String {
        switch device.kind {
        case "phone": "iphone"
        case "tablet": "ipad"
        case "laptop": "laptopcomputer"
        case "desktop": "desktopcomputer"
        default: "network"
        }
    }

    var body: some View {
        HStack(spacing: 12) {
            RowIcon(name: icon)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(device.name).font(.headline).foregroundStyle(Theme.text).lineLimit(1)
                    if !device.managed {
                        Image(systemName: "lock").font(.caption).foregroundStyle(Theme.secondary)
                            .help("Fest in wg0.conf, nicht änderbar")
                            .accessibilityLabel("nicht änderbar")
                    }
                }
                HStack(spacing: 5) {
                    Circle()
                        .fill(device.status == "active" ? Theme.success
                            : device.status == "paused" ? Theme.warning : Theme.secondary.opacity(0.4))
                        .frame(width: 7, height: 7)
                        .accessibilityHidden(true)
                    Text(deviceStatusText(device.status, lastHandshake: device.lastHandshakeAt, now: .now))
                        .font(.callout).foregroundStyle(Theme.secondary)
                }
            }
            Spacer()
            Text(masked(device.ipv4, hidden: hideSensitive)).font(.callout).monospacedDigit().foregroundStyle(Theme.secondary)
                .textSelection(.enabled)
            Group {
                if device.status == "active" {
                    VStack(alignment: .trailing, spacing: 2) {
                        Text("↓ \(formatRate(device.txRate))").foregroundStyle(Theme.text)
                        Text("↑ \(formatRate(device.rxRate))").foregroundStyle(Theme.secondary)
                    }
                } else {
                    Text("\(formatBytes(device.txBytesTotal + device.rxBytesTotal)) gesamt")
                        .foregroundStyle(Theme.secondary)
                }
            }
            .font(.callout)
            .monospacedDigit()
            .frame(width: 110, alignment: .trailing)
            if let edit {
                Button("Aktionen für \(device.name)", systemImage: "ellipsis", action: edit)
                    .labelStyle(.iconOnly)
                    .buttonStyle(SoftButton())
                    .controlSize(.large)
                    .help("Bearbeiten, pausieren, neu einrichten, löschen")
                    .frame(width: 36)
            } else if reservesButton {
                Color.clear.frame(width: 36, height: 1)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .accessibilityElement(children: edit == nil ? .combine : .contain)
    }
}

/// Download above the axis, upload below, on one scale.
private struct TrafficCard: View {
    @Bindable var overview: PanelModel
    @State private var selected: Date?

    private var unit: Calendar.Component { overview.range == .day ? .hour : .day }
    private var points: [Traffic.Point] { overview.traffic?.points ?? [] }
    private var shown: Traffic.Point? {
        guard let selected else { return nil }
        return points.last { $0.t <= selected }
    }

    private func when(_ date: Date) -> String {
        let format = overview.range == .day
            ? Date.FormatStyle().hour(.twoDigits(amPM: .omitted)).minute()
            : Date.FormatStyle().day(.twoDigits).month(.twoDigits)
        return date.formatted(format.locale(Locale(identifier: "de_DE")))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("Verlauf").font(.headline).foregroundStyle(Theme.text)
                Spacer()
                Picker("Zeitraum", selection: $overview.range) {
                    Text("24 Std.").tag(TrafficRange.day)
                    Text("7 Tage").tag(TrafficRange.week)
                    Text("30 Tage").tag(TrafficRange.month)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .fixedSize()
            }
            if let error = overview.trafficError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            if overview.traffic == nil {
                ProgressView().frame(maxWidth: .infinity, minHeight: 150)
            } else if !points.contains(where: { $0.rx > 0 || $0.tx > 0 }) {
                Text("Noch kein Traffic. Sobald ein Gerät Daten überträgt, siehst du hier den Verlauf.")
                    .font(.callout).foregroundStyle(Theme.secondary)
                    .frame(maxWidth: .infinity, minHeight: 150)
            } else {
                readout
                chart
                table
            }
        }
        .padding(16)
        .card()
        .task(id: overview.range) { await overview.loadTraffic() }
    }

    private var readout: some View {
        HStack(spacing: 16) {
            Text(shown.map { when($0.t) } ?? "Gesamt").fontWeight(.semibold).foregroundStyle(Theme.text)
            legend(Theme.accent, "Download", shown?.tx ?? points.reduce(0) { $0 + $1.tx })
            legend(Theme.secondary, "Upload", shown?.rx ?? points.reduce(0) { $0 + $1.rx })
        }
        .font(.callout)
        .monospacedDigit()
    }

    private func legend(_ colour: Color, _ label: String, _ bytes: Int64) -> some View {
        HStack(spacing: 5) {
            RoundedRectangle(cornerRadius: 2).fill(colour).frame(width: 8, height: 8).accessibilityHidden(true)
            Text("\(label) \(formatBytes(bytes))").foregroundStyle(Theme.secondary)
        }
    }

    private var chart: some View {
        Chart(points) { point in
            BarMark(x: .value("Zeit", point.t, unit: unit), y: .value("Download", point.tx))
                .foregroundStyle(Theme.accent)
                .opacity(shown == nil || shown == point ? 1 : 0.45)
            BarMark(x: .value("Zeit", point.t, unit: unit), y: .value("Upload", -point.rx))
                .foregroundStyle(Theme.secondary.opacity(0.6))
                .opacity(shown == nil || shown == point ? 1 : 0.45)
        }
        .chartXSelection(value: $selected)
        .chartYAxis {
            AxisMarks(values: .automatic(desiredCount: 4)) { value in
                AxisGridLine()
                if let bytes = value.as(Int64.self) {
                    AxisValueLabel { Text(formatBytes(abs(bytes))) }
                }
            }
        }
        .frame(height: 170)
    }

    private var table: some View {
        DisclosureGroup("Als Tabelle anzeigen") {
            Grid(alignment: .trailing, horizontalSpacing: 24, verticalSpacing: 4) {
                GridRow {
                    Text("Zeit").gridColumnAlignment(.leading)
                    Text("Download")
                    Text("Upload")
                }
                .fontWeight(.semibold)
                ForEach(points) { point in
                    GridRow {
                        Text(when(point.t))
                        Text(formatBytes(point.tx))
                        Text(formatBytes(point.rx))
                    }
                }
            }
            .monospacedDigit()
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.top, 6)
        }
        .font(.callout)
        .foregroundStyle(Theme.text)
    }
}

private struct LoginForm: View {
    let overview: PanelModel
    @State private var password = ""
    @FocusState private var focused: Bool

    var body: some View {
        VStack(spacing: 14) {
            Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 72, height: 72)
                .accessibilityHidden(true)
            Text("Anmelden").font(.title2.weight(.semibold)).foregroundStyle(Theme.text)
            Text("Mit dem Passwort deines Panels.").foregroundStyle(Theme.secondary)
            SecureField("Passwort", text: $password)
                .textFieldStyle(.roundedBorder)
                .controlSize(.large)
                .frame(width: 260)
                .focused($focused)
                .onSubmit(submit)
            if let error = overview.loginError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
                    .multilineTextAlignment(.center)
            }
            Button(overview.loggingIn ? "Melde an …" : "Anmelden", action: submit)
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .disabled(password.isEmpty || overview.loggingIn)
        }
        .padding(28)
        .card()
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onAppear { focused = true }
    }

    private func submit() {
        guard !password.isEmpty else { return }
        let entered = password
        password = ""
        Task { await overview.login(password: entered) }
    }
}
