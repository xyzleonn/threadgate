import AppKit
import SwiftUI
import UniformTypeIdentifiers
import WebKit

/// The web panel inside the app. It is the only page this view may load.
@MainActor
final class PanelWeb: NSObject, WKNavigationDelegate, WKDownloadDelegate {
    static let shared = PanelWeb()
    private static let host = "10.66.0.1"
    private static let base = URL(string: "http://10.66.0.1:8787/")!

    let view: WKWebView
    private var route = "#/"
    private var loaded = false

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
        route = newRoute
        if loaded {
            // The route is one of our own constants, never outside input.
            view.evaluateJavaScript("location.hash = '\(route)'")
        } else {
            view.load(URLRequest(url: URL(string: Self.base.absoluteString + route)!))
        }
    }

    func reload() {
        loaded = false
        show(route)
    }

    func webView(_: WKWebView, didFinish _: WKNavigation!) { loaded = true }
    func webView(_: WKWebView, didFailProvisionalNavigation _: WKNavigation!, withError _: Error) { loaded = false }

    func webView(
        _: WKWebView, decidePolicyFor action: WKNavigationAction,
        decisionHandler: @escaping @MainActor (WKNavigationActionPolicy) -> Void
    ) {
        if action.shouldPerformDownload { return decisionHandler(.download) }
        decisionHandler(action.request.url?.host() == Self.host ? .allow : .cancel)
    }

    func webView(
        _: WKWebView, decidePolicyFor response: WKNavigationResponse,
        decisionHandler: @escaping @MainActor (WKNavigationResponsePolicy) -> Void
    ) {
        let disposition = (response.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Content-Disposition")
        decisionHandler(disposition?.hasPrefix("attachment") == true ? .download : .allow)
    }

    func webView(_: WKWebView, navigationAction _: WKNavigationAction, didBecome download: WKDownload) {
        download.delegate = self
    }

    func webView(_: WKWebView, navigationResponse _: WKNavigationResponse, didBecome download: WKDownload) {
        download.delegate = self
    }

    /// Device files and backups contain keys: the user chooses where they go.
    func download(_: WKDownload, decideDestinationUsing _: URLResponse, suggestedFilename: String) async -> URL? {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = suggestedFilename
        guard panel.runModal() == .OK, let url = panel.url else { return nil }
        try? FileManager.default.removeItem(at: url)  // the panel already asked about replacing
        return url
    }
}

private struct WebContainer: NSViewRepresentable {
    func makeNSView(context _: Context) -> WKWebView { PanelWeb.shared.view }
    func updateNSView(_: WKWebView, context _: Context) {}
}

struct PanelPage: View {
    let model: Model
    let route: String

    var body: some View {
        if model.isUp {
            WebContainer()
                .onAppear { PanelWeb.shared.show(route) }
                .onChange(of: route) { PanelWeb.shared.show(route) }
                .overlay(alignment: .bottomTrailing) {
                    Button("Neu laden", systemImage: "arrow.clockwise") { PanelWeb.shared.reload() }
                        .labelStyle(.iconOnly)
                        .buttonStyle(.glass)
                        .keyboardShortcut("r")
                        .padding(16)
                }
        } else {
            ContentUnavailableView(
                "Nicht verbunden", systemImage: "lock.open",
                description: Text("Das Panel ist nur durch den Tunnel erreichbar. Verbinde dich unter „Verbindung“."))
        }
    }
}
