import AppKit
import UserNotifications
import WebKit

/// Thistle Mail for the Mac: a window around the same program you get in the terminal, which does all the work.
final class App: NSObject, NSApplicationDelegate, NSWindowDelegate, UNUserNotificationCenterDelegate {
    let page = Page()
    var window: NSWindow!
    let engine = Process(), input = Pipe(), output = Pipe()
    var rest = Data(), waiting: [String] = [], ready = false, leaving = false
    var tool: URL { Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/thistle-mail") }

    func run(_ a: [String]) {
        let p = Process()
        p.executableURL = tool
        p.arguments = a
        try? p.run()
    }

    func applicationDidFinishLaunching(_ n: Notification) {
        menu()
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1240, height: 800), styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: false)
        window.title = "Thistle Mail"
        window.isReleasedWhenClosed = false
        window.minSize = NSSize(width: 380, height: 480)
        window.contentView = page.web
        window.center()
        window.setFrameAutosaveName("main")
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        page.leave = { [unowned self] u in run(["open", u.absoluteString]) }
        page.mailto = { [unowned self] u in run([u]) }
        page.saved = { NSWorkspace.shared.activateFileViewerSelecting([$0]) }
        page.said = { [unowned self] m in said(m) }
        if Bundle.main.bundleIdentifier != nil { UNUserNotificationCenter.current().delegate = self }
        begin()
    }

    func begin() {
        engine.executableURL = tool
        engine.arguments = ["--serve"]
        engine.standardInput = input
        engine.standardOutput = output
        output.fileHandleForReading.readabilityHandler = { [weak self] h in
            let d = h.availableData
            if d.isEmpty { h.readabilityHandler = nil; return }
            DispatchQueue.main.async { self?.hear(d) }
        }
        engine.terminationHandler = { [weak self] _ in DispatchQueue.main.async { self?.ended() } }
        do { try engine.run() } catch { fail(error.localizedDescription) }
    }

    /// The engine talks in lines of JSON.
    func hear(_ d: Data) {
        rest.append(d)
        while let i = rest.firstIndex(of: 10) {
            let line = rest[rest.startIndex..<i]
            rest = Data(rest[rest.index(after: i)...])
            guard let m = try? JSONSerialization.jsonObject(with: line) as? [String: Any] else { continue }
            if let u = m["url"] as? String { page.open(u); ready = true; waiting.forEach { run([$0]) }; waiting = [] }
            if m["show"] != nil { show() }
            if m["quit"] != nil { NSApp.terminate(nil) } // to start again, updated
            if m["already"] != nil { leaving = true; NSApp.terminate(nil) }
        }
    }

    func ended() { if !leaving { fail("Its engine stopped. Your mail is safe with your provider.") } }
    func fail(_ why: String) {
        leaving = true
        let a = NSAlert()
        a.messageText = "Thistle Mail couldn't go on"
        a.informativeText = why
        a.runModal()
        NSApp.terminate(nil)
    }

    func said(_ m: [String: Any]) {
        let c = UNUserNotificationCenter.current()
        switch m["op"] as? String {
        case "badge": NSApp.dockTile.badgeLabel = (m["n"] as? Int).flatMap { $0 > 0 ? String($0) : nil }
        case "ask-notify": c.requestAuthorization(options: [.alert, .sound]) { _, _ in }
        case "notify":
            let n = UNMutableNotificationContent()
            n.title = m["title"] as? String ?? "Thistle Mail"
            n.body = m["text"] as? String ?? ""
            c.requestAuthorization(options: [.alert, .sound]) { ok, _ in if ok { c.add(UNNotificationRequest(identifier: UUID().uuidString, content: n, trigger: nil)) } }
        case "theme": window.appearance = NSAppearance(named: m["dark"] as? Bool == false ? .aqua : .darkAqua)
        default: break
        }
    }
    func userNotificationCenter(_ c: UNUserNotificationCenter, didReceive r: UNNotificationResponse, withCompletionHandler done: @escaping () -> Void) { show(); done() }

    func show() { window.makeKeyAndOrderFront(nil); NSApp.activate(ignoringOtherApps: true) }
    func application(_ a: NSApplication, open urls: [URL]) { for u in urls where u.scheme == "mailto" { ready ? run([u.absoluteString]) : waiting.append(u.absoluteString) } }
    func applicationShouldHandleReopen(_ a: NSApplication, hasVisibleWindows: Bool) -> Bool { show(); return true }
    func applicationWillTerminate(_ n: Notification) {
        leaving = true
        try? input.fileHandleForWriting.close() // it sends what's on its way, then ends by itself
    }

    @objc func write() { show(); page.web.evaluateJavaScript("Compose.open({})") }
    @objc func settings() { show(); page.web.evaluateJavaScript("App.go('settings')") }

    func menu() {
        func item(_ t: String, _ a: Selector?, _ k: String, _ m: NSEvent.ModifierFlags = .command) -> NSMenuItem { let i = NSMenuItem(title: t, action: a, keyEquivalent: k); i.keyEquivalentModifierMask = m; return i }
        let bar = NSMenu()
        for (title, items) in [
            ("Thistle Mail", [item("About Thistle Mail", #selector(NSApplication.orderFrontStandardAboutPanel(_:)), ""), .separator(), item("Settings…", #selector(settings), ","), .separator(), item("Hide Thistle Mail", #selector(NSApplication.hide(_:)), "h"), item("Quit Thistle Mail", #selector(NSApplication.terminate(_:)), "q")]),
            ("File", [item("New Message", #selector(write), "n"), .separator(), item("Close Window", #selector(NSWindow.performClose(_:)), "w")]),
            ("Edit", [item("Undo", Selector(("undo:")), "z"), item("Redo", Selector(("redo:")), "z", [.command, .shift]), .separator(), item("Cut", #selector(NSText.cut(_:)), "x"), item("Copy", #selector(NSText.copy(_:)), "c"), item("Paste", #selector(NSText.paste(_:)), "v"), item("Select All", #selector(NSText.selectAll(_:)), "a")]),
            ("Window", [item("Minimise", #selector(NSWindow.performMiniaturize(_:)), "m"), item("Full Screen", #selector(NSWindow.toggleFullScreen(_:)), "f", [.command, .control])]),
        ] as [(String, [NSMenuItem])] {
            let top = NSMenuItem(), m = NSMenu(title: title)
            items.forEach(m.addItem)
            top.submenu = m
            bar.addItem(top)
        }
        NSApp.mainMenu = bar
    }
}

let app = App()
NSApplication.shared.setActivationPolicy(.regular)
NSApplication.shared.delegate = app
NSApplication.shared.run()
