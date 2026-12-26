import AppKit
import UniformTypeIdentifiers
import WebKit

@MainActor
final class Application: NSObject, NSApplicationDelegate, WKUIDelegate, WKNavigationDelegate {
  private lazy var updates = Updates(index: index)
  private var window: NSWindow!
  private var web: WKWebView!
  private let index = Bundle.main.resourceURL!.appendingPathComponent("Web/index.html")
  private let aboutLinks: Set<String> = {
    guard let file = Bundle.main.url(forResource: "links", withExtension: "json"),
      let data = try? Data(contentsOf: file),
      let links = try? JSONDecoder().decode([String: String].self, from: data)
    else { return [] }
    return Set(links.values.filter { !$0.isEmpty })
  }()

  func applicationDidFinishLaunching(_ notification: Notification) {
    let menu = NSMenu()
    func submenu(_ title: String) -> NSMenu {
      let item = menu.addItem(withTitle: title, action: nil, keyEquivalent: "")
      let sub = NSMenu(title: title)
      item.submenu = sub
      return sub
    }
    let app = submenu("OWHome")
    app.addItem(
      withTitle: "Об OWHome",
      action: #selector(NSApplication.orderFrontStandardAboutPanel(_:)), keyEquivalent: "")
    app.addItem(.separator())
    app.addItem(
      withTitle: "Проверить обновления…", action: #selector(Updates.manual), keyEquivalent: ""
    ).target = updates
    let auto = app.addItem(
      withTitle: "Проверять обновления ежедневно", action: #selector(Updates.toggle(_:)),
      keyEquivalent: "")
    auto.target = updates
    auto.state = updates.automatic ? .on : .off
    app.addItem(.separator())
    app.addItem(
      withTitle: "Скрыть OWHome", action: #selector(NSApplication.hide(_:)),
      keyEquivalent: "h")
    app.addItem(
      withTitle: "Завершить OWHome", action: #selector(NSApplication.terminate(_:)),
      keyEquivalent: "q")
    let edit = submenu("Правка")
    for (title, name, key) in [
      ("Отменить", "undo:", "z"), ("Повторить", "redo:", "Z"), ("Вырезать", "cut:", "x"),
      ("Скопировать", "copy:", "c"), ("Вставить", "paste:", "v"),
      ("Выделить всё", "selectAll:", "a"),
    ] {
      edit.addItem(withTitle: title, action: Selector(name), keyEquivalent: key)
    }
    let win = submenu("Окно")
    win.addItem(
      withTitle: "Свернуть", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
    win.addItem(
      withTitle: "Закрыть", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
    NSApp.mainMenu = menu
    let config = WKWebViewConfiguration()
    config.userContentController.addScriptMessageHandler(
      RouterBridge(index: index), contentWorld: .page, name: "router")
    config.userContentController.addScriptMessageHandler(
      updates, contentWorld: .page, name: "updates")
    updates.onChange = { [weak self] in
      guard let self else { return }
      auto.state = self.updates.automatic ? .on : .off
      self.web.evaluateJavaScript(
        "window.dispatchEvent(new Event('updates-changed'))", completionHandler: nil)
    }
    web = WKWebView(frame: .zero, configuration: config)
    web.uiDelegate = self
    web.navigationDelegate = self
    window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 1190, height: 790),
      styleMask: [.titled, .closable, .resizable, .miniaturizable], backing: .buffered, defer: false
    )
    window.title = "OWHome"
    window.contentMinSize = NSSize(width: 750, height: 540)
    window.contentView = web
    window.isReleasedWhenClosed = false
    window.center()
    window.setFrameAutosaveName("Overview")
    web.loadFileURL(index, allowingReadAccessTo: index.deletingLastPathComponent())
    window.makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
    updates.schedule()
  }
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
  func webView(
    _ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
    decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
  ) {
    if action.navigationType == .linkActivated, action.sourceFrame.isMainFrame,
      RouterBridge.trusted(action.sourceFrame.request.url, index: index),
      RouterBridge.trusted(webView.url, index: index),
      let url = action.request.url, aboutLinks.contains(url.absoluteString)
    {
      decisionHandler(.cancel)
      NSWorkspace.shared.open(url)
      return
    }
    guard RouterBridge.trusted(action.request.url, index: index),
      action.targetFrame?.isMainFrame == true
    else {
      decisionHandler(.cancel)
      return
    }
    decisionHandler(.allow)
  }
  func webView(
    _ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters,
    initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void
  ) {
    guard frame.isMainFrame, RouterBridge.trusted(frame.request.url, index: index),
      RouterBridge.trusted(webView.url, index: index)
    else {
      completionHandler(nil)
      return
    }
    let chooser = NSOpenPanel()
    chooser.canChooseDirectories = false
    chooser.allowsMultipleSelection = parameters.allowsMultipleSelection
    if parameters.allowsMultipleSelection {
      chooser.allowedContentTypes = [.zip, UTType(filenameExtension: "owh") ?? .data]
    }
    chooser.beginSheetModal(for: window) { completionHandler($0 == .OK ? chooser.urls : nil) }
  }
}

MainActor.assumeIsolated {
  let app = NSApplication.shared
  let delegate = Application()
  app.delegate = delegate
  app.setActivationPolicy(.regular)
  withExtendedLifetime(delegate) { app.run() }
}
