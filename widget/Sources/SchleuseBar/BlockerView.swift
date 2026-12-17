import SchleuseCore
import SwiftUI

/// Exceptions and lists of the DNS blocker on the server.
struct BlockerView: View {
    let model: Model
    let panel: PanelModel

    var body: some View {
        PanelGate(model: model, panel: panel) { BlockerPage(panel: panel) }
    }
}

private struct BlockerPage: View {
    let panel: PanelModel
    @State private var domain = ""
    @State private var error: String?
    @State private var busy = false
    @State private var question = ""
    @State private var answer: BlockerCheck?
    @State private var checkError: String?

    var body: some View {
        ScrollView {
            VStack(spacing: 12) {
                Text("Blocker").font(.system(size: 26, weight: .semibold, design: .rounded))
                    .foregroundStyle(Theme.text)
                    .accessibilityAddTraits(.isHeader)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if let state = panel.blocker {
                    if state.installed {
                        summary(state)
                        check(state)
                        exceptions(state)
                        lists(state)
                    } else {
                        missing("Der Blocker ist nicht eingerichtet", "Führe auf dem Mac ./deploy/blocklist.sh aus.")
                    }
                } else if panel.blockerUnknown {
                    missing("Der Server ist noch nicht so weit", "Führe auf dem Mac ./deploy/deploy.sh und ./deploy/blocklist.sh aus.")
                } else {
                    ProgressView("Lade …").frame(maxWidth: .infinity, minHeight: 160)
                }
            }
            .padding(.vertical, 12)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 24)
        }
        .defaultScrollAnchor(.top)
    }

    private func summary(_ state: BlockerState) -> some View {
        HStack(spacing: 12) {
            RowIcon(
                name: state.failed ? "exclamationmark.triangle" : "shield.lefthalf.filled",
                color: state.failed ? Theme.warning : Theme.success)
            VStack(alignment: .leading, spacing: 2) {
                Text("\(state.count.formatted()) Domains gesperrt").font(.headline).foregroundStyle(Theme.text)
                Text(detail(state)).font(.callout).foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            if state.pending || busy {
                ProgressView().controlSize(.small)
            } else {
                Button(
                    state.pausedUntil == nil ? "10 Min. pausieren" : "Fortsetzen",
                    systemImage: state.pausedUntil == nil ? "pause" : "play"
                ) {
                    let minutes = state.pausedUntil == nil ? 10 : 0
                    change { client, cookie throws(PanelError) in
                        try await client.pauseBlocker(minutes: minutes, cookie: cookie)
                    }
                }
                .buttonStyle(SoftButton())
                .disabled(!panel.live)
                Button("Listen aktualisieren", systemImage: "arrow.clockwise") {
                    change { client, cookie throws(PanelError) in try await client.refreshBlocker(cookie: cookie) }
                }
                .buttonStyle(SoftButton())
                .disabled(!panel.live)
            }
        }
        .padding(16)
        .card()
    }

    private func detail(_ state: BlockerState) -> String {
        if !panel.live { return "Keine Verbindung. Der Stand ist nicht aktuell." }
        if state.pending { return "Der Server übernimmt deine Änderung …" }
        if state.failed { return "Die letzte Änderung ist gescheitert. Der Stand davor gilt weiter." }
        if let until = state.pausedUntil {
            return "Pausiert bis \(until.formatted(Date.FormatStyle(date: .omitted, time: .shortened, locale: Locale(identifier: "de_DE")))) Uhr. Zurzeit wird nichts gesperrt."
        }
        guard let updated = state.updatedAt else { return "Aktualisiert sich täglich." }
        return "Listen vom \(updated.formatted(Date.FormatStyle(date: .abbreviated, time: .shortened, locale: Locale(identifier: "de_DE")))), aktualisiert sich täglich."
    }

    private func check(_ state: BlockerState) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Domain prüfen").font(.headline).foregroundStyle(Theme.text)
            Text("Lädt etwas nicht? Hier siehst du, ob der Blocker schuld ist.")
                .font(.callout).foregroundStyle(Theme.secondary)
            HStack {
                TextField("Adresse oder Domain", text: $question)
                    .textFieldStyle(.roundedBorder)
                    .autocorrectionDisabled()
                    .onSubmit(ask)
                    .accessibilityLabel("Domain prüfen")
                Button("Prüfen", action: ask)
                    .buttonStyle(SoftButton())
                    .disabled(!panel.live || question.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            if let checkError {
                Text(checkError).font(.callout).foregroundStyle(Theme.danger)
            }
            if let answer {
                Divider()
                HStack(spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("\(answer.domain) ist \(answer.blocked ? "gesperrt" : "nicht gesperrt")")
                            .font(.callout.weight(.medium))
                            .foregroundStyle(answer.blocked ? Theme.warning : Theme.success)
                            .textSelection(.enabled)
                        Text(explanation(answer, state))
                            .font(.callout).foregroundStyle(Theme.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Spacer()
                    if answer.blocked, let rule = answer.rule {
                        Button("Erlauben") {
                            save(state, allow: state.allow + [rule]) { self.answer = nil }
                        }
                        .buttonStyle(SoftButton())
                        .disabled(busy || !panel.live)
                        .help("\(rule) als Ausnahme eintragen")
                    }
                }
            }
        }
        .padding(16)
        .card()
    }

    private func explanation(_ answer: BlockerCheck, _ state: BlockerState) -> String {
        if answer.blocked {
            let source = answer.lists.isEmpty ? "" : " Aus: \(answer.lists.joined(separator: ", "))."
            return "Regel: \(answer.rule ?? answer.domain).\(source)"
        }
        if state.pausedUntil != nil { return "Der Blocker ist gerade pausiert." }
        if answer.allowed { return "Durch deine Ausnahme erlaubt." }
        return "Keine aktive Liste sperrt sie. Liegt es am VPN, dann an etwas anderem als dem Blocker."
    }

    private func ask() {
        let domain = question.trimmingCharacters(in: .whitespaces)
        guard !domain.isEmpty, panel.live else { return }
        checkError = nil
        answer = nil
        Task {
            do {
                answer = try await panel.perform { client, cookie throws(PanelError) in
                    try await client.checkBlocker(domain, cookie: cookie)
                }
            } catch let failure as PanelError {
                checkError = failure.message
            }
        }
    }

    private func exceptions(_ state: BlockerState) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Ausnahmen").font(.headline).foregroundStyle(Theme.text)
            Text("Diese Domains und ihre Unterdomains werden nie gesperrt, auf allen Geräten.")
                .font(.callout).foregroundStyle(Theme.secondary)
                .fixedSize(horizontal: false, vertical: true)
            HStack {
                TextField("beispiel.de", text: $domain)
                    .textFieldStyle(.roundedBorder)
                    .autocorrectionDisabled()
                    .onSubmit { add(state) }
                    .accessibilityLabel("Domain erlauben")
                Button("Erlauben") { add(state) }
                    .buttonStyle(SoftButton())
                    .disabled(busy || !panel.live || entry.isEmpty)
            }
            if let error {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            ForEach(state.allow, id: \.self) { allowed in
                Divider()
                HStack {
                    Text(allowed).foregroundStyle(Theme.text).textSelection(.enabled)
                    Spacer()
                    Button("\(allowed) entfernen", systemImage: "xmark") {
                        save(state, allow: state.allow.filter { $0 != allowed })
                    }
                    .labelStyle(.iconOnly)
                    .buttonStyle(.borderless)
                    .disabled(busy || !panel.live)
                    .help("Ausnahme entfernen")
                }
            }
        }
        .padding(16)
        .card()
    }

    private func lists(_ state: BlockerState) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Listen").font(.headline).foregroundStyle(Theme.text)
            ForEach(state.lists) { list in
                Divider()
                Toggle(isOn: Binding(
                    get: { list.enabled },
                    set: { on in
                        let off = state.lists.filter { $0.id == list.id ? !on : !$0.enabled }.map(\.id)
                        save(state, disabled: off)
                    })
                ) {
                    Text(list.name).foregroundStyle(Theme.text).frame(maxWidth: .infinity, alignment: .leading)
                }
                .toggleStyle(.switch)
                .disabled(busy || !panel.live)
            }
        }
        .padding(16)
        .card()
    }

    private func missing(_ title: String, _ text: String) -> some View {
        ContentUnavailableView(title, systemImage: "shield.slash", description: Text(text)).card()
    }

    private var entry: String { domain.trimmingCharacters(in: .whitespaces) }

    private func add(_ state: BlockerState) {
        guard !entry.isEmpty, !busy, panel.live else { return }
        save(state, allow: state.allow + [entry]) { domain = "" }
    }

    private func save(
        _ state: BlockerState, allow: [String]? = nil, disabled: [String]? = nil, then: @escaping () -> Void = {}
    ) {
        let allow = allow ?? state.allow
        let disabled = disabled ?? state.lists.filter { !$0.enabled }.map(\.id)
        change(then) { client, cookie throws(PanelError) in
            try await client.saveBlocker(allow: allow, disabled: disabled, cookie: cookie)
        }
    }

    private func change(
        _ then: @escaping () -> Void = {},
        _ action: @escaping @Sendable (PanelClient, String) async throws(PanelError) -> Void
    ) {
        busy = true
        error = nil
        // An earlier answer may no longer be true afterwards.
        answer = nil
        Task {
            do {
                try await panel.perform(action)
                then()
            } catch let failure as PanelError {
                error = failure.message
            }
            busy = false
        }
    }
}
