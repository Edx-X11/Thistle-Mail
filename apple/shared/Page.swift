import WebKit
#if os(iOS)
import UIKit
#else
import AppKit
#endif

/// The page and what it may ask of the device. Shared by the Mac and iPhone apps.
final class Page: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate {
    let web: WKWebView
    var home = ""
    /// Opens a link outside the app, writes a mailto: link, shows a notice, and says a file has been saved.
    var leave: (URL) -> Void = { _ in }
    var mailto: (String) -> Void = { _ in }
    var said: ([String: Any]) -> Void = { _ in }
    var saved: (URL) -> Void = { _ in }
    private var places: [ObjectIdentifier: URL] = [:]

    override init() {
        let c = WKWebViewConfiguration()
        c.websiteDataStore = .nonPersistent() // everything worth keeping is in the engine, encrypted
        c.mediaTypesRequiringUserActionForPlayback = []
        #if os(iOS)
        c.allowsInlineMediaPlayback = true
        c.dataDetectorTypes = []
        #endif
        web = WKWebView(frame: .zero, configuration: c)
        super.init()
        c.userContentController.add(self, name: "shell")
        web.navigationDelegate = self
        web.uiDelegate = self
        web.allowsLinkPreview = false
    }

    func open(_ address: String) {
        guard let u = URL(string: address) else { return }
        home = String(address.prefix(while: { $0 != "?" }))
        web.load(URLRequest(url: u))
    }

    private func out(_ u: URL) {
        switch u.scheme ?? "" {
        case "mailto": mailto(u.absoluteString)
        case "https", "http", "tel": leave(u)
        default: break
        }
    }

    // MARK: getting about
    func webView(_ v: WKWebView, decidePolicyFor a: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let u = a.request.url else { return decisionHandler(.cancel) }
        if a.shouldPerformDownload { return decisionHandler(.download) }
        if u.scheme == "about" || u.scheme == "blob" || (!home.isEmpty && u.absoluteString.hasPrefix(home)) { return decisionHandler(.allow) }
        out(u)
        decisionHandler(.cancel)
    }
    func webView(_ v: WKWebView, decidePolicyFor r: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        let d = (r.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Content-Disposition") ?? ""
        decisionHandler(d.hasPrefix("attachment") || !r.canShowMIMEType ? .download : .allow)
    }
    func webView(_ v: WKWebView, createWebViewWith c: WKWebViewConfiguration, for a: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let u = a.request.url { out(u) }
        return nil
    }
    func webViewWebContentProcessDidTerminate(_ v: WKWebView) { v.reload() }

    // MARK: files
    func webView(_ v: WKWebView, navigationAction: WKNavigationAction, didBecome d: WKDownload) { d.delegate = self }
    func webView(_ v: WKWebView, navigationResponse: WKNavigationResponse, didBecome d: WKDownload) { d.delegate = self }
    func download(_ d: WKDownload, decideDestinationUsing r: URLResponse, suggestedFilename n: String, completionHandler: @escaping (URL?) -> Void) {
        let m = FileManager.default
        #if os(iOS)
        let dir = m.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try? m.createDirectory(at: dir, withIntermediateDirectories: true)
        #else
        let dir = m.urls(for: .downloadsDirectory, in: .userDomainMask)[0]
        #endif
        let name = n.replacingOccurrences(of: "/", with: "_"), base = (name as NSString).deletingPathExtension, ext = (name as NSString).pathExtension
        var to = dir.appendingPathComponent(name), i = 2
        while m.fileExists(atPath: to.path) { to = dir.appendingPathComponent("\(base) \(i)" + (ext.isEmpty ? "" : ".\(ext)")); i += 1 }
        places[ObjectIdentifier(d)] = to
        completionHandler(to)
    }
    func downloadDidFinish(_ d: WKDownload) { if let u = places.removeValue(forKey: ObjectIdentifier(d)) { saved(u) } }
    func download(_ d: WKDownload, didFailWithError e: Error, resumeData: Data?) {
        places.removeValue(forKey: ObjectIdentifier(d))
        web.evaluateJavaScript("toast('That file could not be saved.')")
    }

    // MARK: what the page asks
    func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
        guard m.frameInfo.isMainFrame, let b = m.body as? [String: Any] else { return }
        said(b)
    }

    #if os(macOS)
    func webView(_ v: WKWebView, runOpenPanelWith p: WKOpenPanelParameters, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let o = NSOpenPanel()
        o.allowsMultipleSelection = p.allowsMultipleSelection
        o.canChooseDirectories = false
        o.begin { completionHandler($0 == .OK ? o.urls : nil) }
    }
    func webView(_ v: WKWebView, runJavaScriptAlertPanelWithMessage t: String, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let a = NSAlert(); a.messageText = t; a.runModal(); completionHandler()
    }
    func webView(_ v: WKWebView, runJavaScriptConfirmPanelWithMessage t: String, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let a = NSAlert(); a.messageText = t; a.addButton(withTitle: "OK"); a.addButton(withTitle: "Cancel"); completionHandler(a.runModal() == .alertFirstButtonReturn)
    }
    #else
    private func ask(_ t: String, _ buttons: [UIAlertAction], _ no: () -> Void) {
        guard var top = web.window?.rootViewController else { return no() }
        while let p = top.presentedViewController { top = p }
        let a = UIAlertController(title: nil, message: t, preferredStyle: .alert)
        buttons.forEach(a.addAction)
        top.present(a, animated: true)
    }
    func webView(_ v: WKWebView, runJavaScriptAlertPanelWithMessage t: String, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping () -> Void) {
        ask(t, [UIAlertAction(title: "OK", style: .default) { _ in completionHandler() }], completionHandler)
    }
    func webView(_ v: WKWebView, runJavaScriptConfirmPanelWithMessage t: String, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        ask(t, [UIAlertAction(title: "Cancel", style: .cancel) { _ in completionHandler(false) }, UIAlertAction(title: "OK", style: .default) { _ in completionHandler(true) }]) { completionHandler(false) }
    }
    #endif
}
