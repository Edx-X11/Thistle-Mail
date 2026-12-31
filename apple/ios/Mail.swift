import BackgroundTasks
import SwiftUI
import UserNotifications
import WebKit

/// The engine, in Go, linked into the app.
enum Core {
    static func take(_ p: UnsafeMutablePointer<CChar>?) -> Any? {
        guard let p else { return nil }
        defer { TMFree(p) }
        return try? JSONSerialization.jsonObject(with: Data(String(cString: p).utf8))
    }
    static func start() throws -> String {
        let dir = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true).appendingPathComponent("mail")
        let key = try Key.get().base64EncodedString()
        let r = dir.path.withCString { d in key.withCString { k in "ios".withCString { p in take(TMStart(UnsafeMutablePointer(mutating: d), UnsafeMutablePointer(mutating: k), UnsafeMutablePointer(mutating: p))) } } } as? [String: String]
        if let u = r?["url"] { return u }
        throw Problem(text: r?["error"] ?? "The mail engine didn't start.")
    }
    static func wake() -> String? { (take(TMWake()) as? [String: String])?["url"] }
    static func check() -> [[String: Any]] { take(TMCheck()) as? [[String: Any]] ?? [] }
    static func mailto(_ s: String) { s.withCString { TMMailto(UnsafeMutablePointer(mutating: $0)) } }
}
struct Problem: LocalizedError { let text: String; var errorDescription: String? { text } }

/// The storage key, in this device's Keychain. It never moves to another device or a backup.
enum Key {
    static func get() throws -> Data {
        let q: [CFString: Any] = [kSecClass: kSecClassGenericPassword, kSecAttrService: "Thistle Mail", kSecAttrAccount: "storage"]
        var out: CFTypeRef?
        let s = SecItemCopyMatching(q.merging([kSecReturnData: true]) { $1 } as CFDictionary, &out)
        if s == errSecSuccess, let d = out as? Data, d.count == 32 { return d }
        guard s == errSecItemNotFound else { throw Problem(text: "The Keychain didn't give Thistle Mail its key (\(s)).") }
        var b = Data(count: 32)
        guard b.withUnsafeMutableBytes({ SecRandomCopyBytes(kSecRandomDefault, 32, $0.baseAddress!) }) == errSecSuccess else { throw Problem(text: "A key couldn't be made.") }
        let a = SecItemAdd(q.merging([kSecValueData: b, kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly]) { $1 } as CFDictionary, nil)
        guard a == errSecSuccess else { throw Problem(text: "The key couldn't be saved in the Keychain (\(a)).") }
        return b
    }
}

final class Model: ObservableObject {
    static let shared = Model()
    let page = Page()
    @Published var problem: String?
    @Published var back = Color(red: 0.059, green: 0.031, blue: 0.047)
    @Published var dark = true
    @Published var file: URL?
    var begun = false

    init() {
        page.leave = { UIApplication.shared.open($0) }
        page.mailto = { Core.mailto($0) }
        page.saved = { [weak self] u in self?.file = u }
        page.said = { [weak self] in self?.said($0) }
        page.web.isOpaque = false
        page.web.scrollView.bounces = false
        page.web.scrollView.contentInsetAdjustmentBehavior = .never
    }
    func begin() {
        if begun { // the system may have closed our port while we slept
            DispatchQueue.global().async { let u = Core.wake(); DispatchQueue.main.async { if let u, !u.hasPrefix(self.page.home) { self.page.open(u) } } }
            return
        }
        begun = true
        DispatchQueue.global().async {
            do { let u = try Core.start(); DispatchQueue.main.async { self.page.open(u) } } catch { DispatchQueue.main.async { self.problem = error.localizedDescription } }
        }
    }
    func said(_ m: [String: Any]) {
        let c = UNUserNotificationCenter.current()
        switch m["op"] as? String {
        case "badge": c.setBadgeCount(m["n"] as? Int ?? 0)
        case "ask-notify": c.requestAuthorization(options: [.alert, .sound, .badge]) { _, _ in }
        case "notify": Self.note(m["title"] as? String ?? "Thistle Mail", m["text"] as? String ?? "")
        case "theme":
            dark = m["dark"] as? Bool ?? true
            if let h = m["bg"] as? String, let n = Int(h.dropFirst(), radix: 16) { back = Color(red: Double(n >> 16 & 255) / 255, green: Double(n >> 8 & 255) / 255, blue: Double(n & 255) / 255) }
        default: break
        }
    }
    static func note(_ title: String, _ text: String) {
        let n = UNMutableNotificationContent()
        n.title = title
        n.body = text
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: UUID().uuidString, content: n, trigger: nil))
    }
    static func plan() {
        let r = BGAppRefreshTaskRequest(identifier: "xyz.etworks.thistle.mail.check")
        r.earliestBeginDate = Date(timeIntervalSinceNow: 900)
        try? BGTaskScheduler.shared.submit(r)
    }
    static func look() async {
        plan()
        let l = await Task.detached { _ = try? Core.start(); return Core.check() }.value
        if l.count > 3 { note("Thistle Mail", "You have \(l.count) new messages.") } else {
            for m in l { let f = m["from"] as? [String: Any], n = f?["name"] as? String ?? "", s = m["subject"] as? String ?? ""; note(n.isEmpty ? f?["email"] as? String ?? "New mail" : n, s.isEmpty ? "No subject" : s) }
        }
    }
}

struct Web: UIViewRepresentable {
    func makeUIView(context: Context) -> WKWebView { Model.shared.page.web }
    func updateUIView(_ v: WKWebView, context: Context) {}
}
struct Share: UIViewControllerRepresentable {
    let url: URL
    func makeUIViewController(context: Context) -> UIActivityViewController { UIActivityViewController(activityItems: [url], applicationActivities: nil) }
    func updateUIViewController(_ v: UIActivityViewController, context: Context) {}
}
extension URL: @retroactive Identifiable { public var id: String { absoluteString } }

@main struct MailApp: App {
    @ObservedObject var m = Model.shared
    @Environment(\.scenePhase) var phase
    var body: some Scene {
        WindowGroup {
            ZStack { m.back.ignoresSafeArea(); Web().ignoresSafeArea(.container, edges: .all) }
                .preferredColorScheme(m.dark ? .dark : .light)
                .alert("Thistle Mail couldn't start", isPresented: .constant(m.problem != nil)) {} message: { Text(m.problem ?? "") }
                .sheet(item: $m.file) { Share(url: $0) }
                .onOpenURL { if $0.scheme == "mailto" { Core.mailto($0.absoluteString) } }
        }
        .onChange(of: phase) { _, p in if p == .active { m.begin() } else if p == .background { Model.plan() } }
        .backgroundTask(.appRefresh("xyz.etworks.thistle.mail.check")) { await Model.look() }
    }
}
