import AppKit
import SchleuseCore
import SwiftUI
import UniformTypeIdentifiers
import WebKit

/// The web panel inside the app. It is the only page this view may load.
@MainActor
final class PanelWeb: NSObject, ObservableObject, WKNavigationDelegate, WKDownloadDelegate {
    private static var current: PanelWeb?
    static var shared: PanelWeb {
        if let current { return current }
        let panel = PanelWeb()
        current = panel
        return panel
    }

    static func stop() {
        guard let panel = current else { return }
        current = nil
        for download in panel.downloads { download.cancel { _ in } }
        panel.downloads.removeAll()
        for file in panel.files.values { file.discard() }
        panel.files.removeAll()
        panel.view.stopLoading()
        panel.view.navigationDelegate = nil
        panel.view.loadHTMLString("", baseURL: nil)
    }

    private var allowed: Bool {
        Self.current === self && Model.shared.panelAvailable && Model.shared.sample?.routesToPanel == true
    }

    let view: WKWebView
    private var route = "#/"
    private var loaded = false
    @Published private(set) var failed = false
    private var navigation: WKNavigation?
    private var downloads = Set<WKDownload>()
    private var files = [WKDownload: StagedDownload]()

    private override init() {
        let config = WKWebViewConfiguration()
        // The app has its own tabs; the panel hides its navigation.
        config.userContentController.addUserScript(
            WKUserScript(
                source: "document.documentElement.dataset.embedded = 'mac'",
                injectionTime: .atDocumentStart, forMainFrameOnly: true))
        view = WKWebView(frame: .zero, configuration: config)
        super.init()
        view.navigationDelegate = self
        view.underPageBackgroundColor = .clear
    }

    func show(_ newRoute: String) {
        guard allowed else { return }
        route = newRoute
        if loaded {
            // The route is one of our own constants, never outside input.
            view.evaluateJavaScript("location.hash = '\(route)'")
        } else {
            failed = false
            var request = URLRequest(url: URL(string: PanelOrigin.base.absoluteString + route)!)
            request.timeoutInterval = 10
            navigation = view.load(request)
            if navigation == nil { failed = true }
        }
    }

    func reload() {
        loaded = false
        show(route)
    }

    func webView(_: WKWebView, didFinish item: WKNavigation!) {
        guard item === navigation else { return }
        loaded = true
        failed = false
    }

    private func fail() {
        loaded = false
        failed = true
    }

    func webView(_: WKWebView, didFailProvisionalNavigation item: WKNavigation!, withError _: Error) {
        if item === navigation { fail() }
    }

    func webView(_: WKWebView, didFail item: WKNavigation!, withError _: Error) {
        if item === navigation { fail() }
    }

    func webViewWebContentProcessDidTerminate(_: WKWebView) { fail() }

    func webView(
        _: WKWebView, decidePolicyFor action: WKNavigationAction,
        decisionHandler: @escaping @MainActor (WKNavigationActionPolicy) -> Void
    ) {
        guard allowed, PanelOrigin.allows(action.request.url, download: action.shouldPerformDownload) else {
            return decisionHandler(.cancel)
        }
        decisionHandler(action.shouldPerformDownload ? .download : .allow)
    }

    func webView(
        _: WKWebView, decidePolicyFor response: WKNavigationResponse,
        decisionHandler: @escaping @MainActor (WKNavigationResponsePolicy) -> Void
    ) {
        guard allowed, PanelOrigin.allows(response.response.url) else { return decisionHandler(.cancel) }
        if response.isForMainFrame, let http = response.response as? HTTPURLResponse, http.statusCode >= 400 {
            fail()
            return decisionHandler(.cancel)
        }
        let disposition = (response.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Content-Disposition")
        decisionHandler(disposition?.hasPrefix("attachment") == true ? .download : .allow)
    }

    func webView(_: WKWebView, navigationAction _: WKNavigationAction, didBecome download: WKDownload) {
        downloads.insert(download)
        download.delegate = self
    }

    func webView(_: WKWebView, navigationResponse _: WKNavigationResponse, didBecome download: WKDownload) {
        downloads.insert(download)
        download.delegate = self
    }

    private func reportDownloadError() {
        let alert = NSAlert()
        alert.messageText = "Die Datei konnte nicht gespeichert werden."
        alert.informativeText = "Eine vorhandene Datei bleibt erhalten. Versuche es erneut."
        alert.runModal()
    }

    func downloadDidFinish(_ download: WKDownload) {
        downloads.remove(download)
        guard let file = files.removeValue(forKey: download) else { return }
        do { try file.commit() } catch { reportDownloadError() }
    }

    func download(_ download: WKDownload, didFailWithError _: Error, resumeData _: Data?) {
        downloads.remove(download)
        if let file = files.removeValue(forKey: download) {
            file.discard()
            reportDownloadError()
        }
    }

    func download(_ download: WKDownload, decideDestinationUsing _: URLResponse, suggestedFilename: String) async -> URL? {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = suggestedFilename
        guard allowed, panel.runModal() == .OK, allowed, let url = panel.url else {
            downloads.remove(download)
            return nil
        }
        do {
            let file = try StagedDownload(destination: url)
            files[download] = file
            return file.temporary
        } catch {
            downloads.remove(download)
            reportDownloadError()
            return nil
        }
    }
}

private struct WebContainer: NSViewRepresentable {
    @ObservedObject var panel: PanelWeb
    func makeNSView(context _: Context) -> WKWebView { panel.view }
    func updateNSView(_: WKWebView, context _: Context) {}
}

struct PanelPage: View {
    let model: Model
    let route: String

    var body: some View {
        if model.panelAvailable {
            PanelContent(panel: PanelWeb.shared, route: route)
                .id(model.generation)
        } else {
            ContentUnavailableView(
                model.isUp ? "Verbindung ungeprüft" : "Nicht verbunden", systemImage: "lock.open",
                description: Text("Das Panel öffnet sich, sobald dein Server über den VPN antwortet."))
        }
    }
}

private struct PanelContent: View {
    @ObservedObject var panel: PanelWeb
    let route: String

    var body: some View {
        ZStack {
            WebContainer(panel: panel).opacity(panel.failed ? 0 : 1)
            if panel.failed {
                ContentUnavailableView {
                    Label("Panel nicht geladen", systemImage: "exclamationmark.triangle")
                } description: {
                    Text("Prüfe deine Verbindung und versuche es erneut.")
                } actions: {
                    Button("Erneut versuchen", action: panel.reload).keyboardShortcut("r")
                }
            }
        }
        .onAppear { panel.show(route) }
        .onChange(of: route) { panel.show(route) }
        .overlay(alignment: .bottomTrailing) {
            if !panel.failed {
                Button("Neu laden", systemImage: "arrow.clockwise", action: panel.reload)
                    .labelStyle(.iconOnly)
                    .buttonStyle(.glass)
                    .keyboardShortcut("r")
                    .padding(16)
            }
        }
    }
}
