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
        guard let updated = state.updatedAt else { return "Aktualisiert sich täglich." }
        return "Listen vom \(updated.formatted(Date.FormatStyle(date: .abbreviated, time: .shortened, locale: Locale(identifier: "de_DE")))), aktualisiert sich täglich."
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
