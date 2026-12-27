import AppKit
import Network
import Sparkle
import WebKit

private let repository = "OWHome/app"

private struct Release: Decodable {
  let tag_name: String
  let prerelease, draft: Bool
  let assets: [Asset]
  struct Asset: Decodable {
    let id: Int
    let name: String
    let size: Int
  }
  var version: String { String(tag_name.dropFirst()) }
  var valid: Bool {
    !draft && !prerelease
      && tag_name.range(
        of: #"^v[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$"#,
        options: .regularExpression) != nil
  }
  func asset(_ name: String, limit: Int) throws -> Asset {
    guard let item = assets.first(where: { $0.name == name }), item.id > 0,
      (1...limit).contains(item.size)
    else { throw UpdateError.incomplete }
    return item
  }
}

private enum UpdateError: LocalizedError {
  case unavailable, incomplete, invalid
  var errorDescription: String? {
    switch self {
    case .unavailable:
      return
        "Проверь подключение к GitHub. Для закрытого репозитория нужен вход в GitHub CLI (gh auth login) с доступом к проекту."
    case .incomplete: return "В релизе нет полного комплекта файлов для этого Mac."
    case .invalid: return "Не удалось проверить файлы обновления. Установка отменена."
    }
  }
}

private struct Package {
  let version: String
  let signature: String
  let image: Release.Asset
}

// GitHub CLI handles authentication for private builds. No token reaches the WebView.
private enum GitHub {
  static func fetch(_ endpoint: String, binary: Bool = false, limit: Int) async throws -> Data {
    let api = "repos/" + repository + endpoint
    let accept = binary ? "application/octet-stream" : "application/vnd.github+json"
    let paths = ["/opt/homebrew/bin/gh", "/usr/local/bin/gh"]
    if let gh = paths.first(where: { FileManager.default.isExecutableFile(atPath: $0) }) {
      let process = Process()
      let pipe = Pipe()
      process.executableURL = URL(fileURLWithPath: gh)
      process.arguments = ["api", "--hostname", "github.com", "-H", "Accept: " + accept, api]
      process.environment = [
        "HOME": NSHomeDirectory(), "PATH": "/usr/bin:/bin:/usr/sbin:/sbin",
        "GH_PROMPT_DISABLED": "1", "GH_NO_UPDATE_NOTIFIER": "1",
      ]
      process.standardOutput = pipe
      process.standardInput = FileHandle.nullDevice
      process.standardError = FileHandle.nullDevice
      try process.run()
      let timeout = DispatchWorkItem { if process.isRunning { process.terminate() } }
      DispatchQueue.global().asyncAfter(deadline: .now() + 90, execute: timeout)
      defer {
        timeout.cancel()
        if process.isRunning { process.terminate() }
      }
      var data = Data()
      while let chunk = try pipe.fileHandleForReading.read(upToCount: 65536), !chunk.isEmpty {
        guard data.count + chunk.count <= limit else { throw UpdateError.invalid }
        data.append(chunk)
      }
      process.waitUntilExit()
      guard process.terminationStatus == 0 else { throw UpdateError.unavailable }
      return data
    }
    // Public repositories also work without gh.
    guard let url = URL(string: "https://api.github.com/" + api) else { throw UpdateError.invalid }
    var request = URLRequest(
      url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 60)
    request.setValue(accept, forHTTPHeaderField: "Accept")
    let (data, response) = try await URLSession(configuration: .ephemeral).data(for: request)
    guard (response as? HTTPURLResponse)?.statusCode == 200, data.count <= limit else {
      throw UpdateError.unavailable
    }
    return data
  }

  static func check(after installed: String) async throws -> Package? {
    let json = try await fetch("/releases?per_page=30", limit: 4_000_000)
    let releases = try JSONDecoder().decode([Release].self, from: json)
    guard
      let next = releases.filter(\.valid).max(by: {
        $0.version.compare($1.version, options: .numeric) == .orderedAscending
      }), next.version.compare(installed, options: .numeric) == .orderedDescending
    else { return nil }
    #if arch(x86_64)
      let architecture = "x86_64"
    #elseif arch(arm64)
      let architecture = "arm64"
    #else
      #error("Unsupported Mac architecture")
    #endif
    let name = "OpenWrt-Home-\(next.version)-\(architecture).dmg"
    let dmg = try next.asset(name, limit: 128 * 1024 * 1024)
    let sig = try next.asset(name + ".sig", limit: 256)
    let raw = try await fetch("/releases/assets/\(sig.id)", binary: true, limit: sig.size)
    let signature = String(decoding: raw, as: UTF8.self).trimmingCharacters(
      in: .whitespacesAndNewlines)
    guard Data(base64Encoded: signature)?.count == 64 else { throw UpdateError.invalid }
    return Package(version: next.version, signature: signature, image: dmg)
  }

  static func download(_ dmg: Release.Asset) async throws -> Data {
    let image = try await fetch("/releases/assets/\(dmg.id)", binary: true, limit: dmg.size)
    guard image.count == dmg.size else { throw UpdateError.invalid }
    return image
  }
}

// Sparkle needs HTTP URLs. Expose just the appcast and the approved download on an ephemeral
// loopback port for the lifetime of one update session, without exposing GitHub credentials.
private final class Feed {
  private let listener: NWListener
  private let queue = DispatchQueue(label: "Home.Feed")
  private let prefix = "/" + UUID().uuidString + "/"
  private let package: Package
  private var approved = false
  func approveDownload() {
    queue.async { self.approved = true }
  }
  init(_ package: Package) throws {
    self.package = package
    let options = NWParameters.tcp
    options.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
    listener = try NWListener(using: options)
  }
  deinit { listener.cancel() }
  func start(completion: @escaping (String?) -> Void) {
    listener.newConnectionHandler = { [weak self] connection in
      guard let self else {
        connection.cancel()
        return
      }
      connection.start(queue: self.queue)
      self.queue.asyncAfter(deadline: .now() + 120) { connection.cancel() }
      self.receive(connection, Data())
    }
    listener.stateUpdateHandler = { [weak self] state in
      guard let self else { return }
      switch state {
      case .ready:
        guard let port = self.listener.port else { return }
        self.listener.stateUpdateHandler = nil
        completion("http://127.0.0.1:\(port.rawValue)" + self.prefix + "appcast.xml")
      case .failed(_):
        self.listener.stateUpdateHandler = nil
        completion(nil)
      default: break
      }
    }
    listener.start(queue: queue)
  }
  private func receive(_ connection: NWConnection, _ prior: Data) {
    connection.receive(minimumIncompleteLength: 1, maximumLength: 8192) {
      [weak self] chunk, _, end, error in
      guard let self, let chunk, error == nil, prior.count + chunk.count <= 16384 else {
        connection.cancel()
        return
      }
      let buffer = prior + chunk
      let request = String(decoding: buffer, as: UTF8.self)
      guard request.contains("\r\n\r\n") else {
        if end { connection.cancel() } else { self.receive(connection, buffer) }
        return
      }
      if request.hasPrefix("GET " + self.prefix + "appcast.xml HTTP/") {
        let xml = """
          <?xml version="1.0" encoding="utf-8"?>
          <rss version="2.0" xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle">
          <channel><title>OWHome</title><item>
          <title>OWHome \(self.package.version)</title>
          <sparkle:version>\(self.package.version)</sparkle:version>
          <sparkle:minimumSystemVersion>14.0</sparkle:minimumSystemVersion>
          <enclosure url="Home.dmg" type="application/octet-stream" length="\(self.package.image.size)" sparkle:edSignature="\(self.package.signature)"/>
          </item></channel></rss>
          """
        self.send(Data(xml.utf8), type: "application/xml", to: connection)
      } else if self.approved && request.hasPrefix("GET " + self.prefix + "Home.dmg HTTP/") {
        self.approved = false
        Task {
          do {
            let image = try await GitHub.download(self.package.image)
            self.send(image, type: "application/octet-stream", to: connection)
          } catch {
            connection.cancel()
          }
        }
      } else {
        connection.cancel()
      }
    }
  }
  private func send(_ body: Data, type: String, to connection: NWConnection) {
    let header =
      "HTTP/1.1 200 OK\r\nContent-Type: \(type)\r\nContent-Length: \(body.count)\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n"
    connection.send(
      content: Data(header.utf8) + body,
      completion: .contentProcessed { _ in connection.cancel() })
  }
}

@MainActor final class Updates: NSObject, SPUUpdaterDelegate, WKScriptMessageHandlerWithReply {
  private let index: URL
  init(index: URL) { self.index = index }
  var onChange: (() -> Void)?
  private var feed: Feed?
  private var feedURL: String?
  private var checking = false {
    didSet { onChange?() }
  }
  private lazy var controller = SPUStandardUpdaterController(
    startingUpdater: false, updaterDelegate: self, userDriverDelegate: nil)
  private var started = false
  private let settings = UserDefaults.standard
  var automatic: Bool {
    get { settings.bool(forKey: "DailyUpdateChecks") }
    set {
      settings.set(newValue, forKey: "DailyUpdateChecks")
      onChange?()
      checkIfDue()
    }
  }
  func userContentController(
    _ userContentController: WKUserContentController,
    didReceive message: WKScriptMessage, replyHandler: @escaping (Any?, String?) -> Void
  ) {
    guard message.frameInfo.isMainFrame,
      RouterBridge.trusted(message.frameInfo.request.url, index: index),
      RouterBridge.trusted(message.webView?.url, index: index),
      let action = message.body as? String
    else {
      replyHandler(nil, "denied")
      return
    }
    switch action {
    case "status": break
    case "enable": automatic = true
    case "disable": automatic = false
    case "check": manual()
    default:
      replyHandler(nil, "denied")
      return
    }
    replyHandler(["automatic": automatic, "checking": checking], nil)
  }

  func schedule() {
    checkIfDue()
    Timer.scheduledTimer(withTimeInterval: 3600, repeats: true) { [weak self] _ in
      Task { @MainActor in self?.checkIfDue() }
    }
  }
  private func checkIfDue() {
    let date = settings.object(forKey: "LastCheck") as? Date ?? .distantPast
    if automatic && Date().timeIntervalSince(date) >= 86400 { check(manual: false) }
  }
  @objc func toggle(_ item: NSMenuItem) { automatic.toggle() }
  @objc func manual() { check(manual: true) }
  private func alert(_ text: String) {
    let box = NSAlert()
    box.messageText = "Обновление OWHome"
    box.informativeText = text
    box.runModal()
  }
  private func check(manual: Bool) {
    guard !checking else {
      if manual { alert("Проверка уже идёт.") }
      return
    }
    checking = true
    settings.set(Date(), forKey: "LastCheck")
    let installed = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as! String
    Task { [self] in
      do {
        guard let package = try await GitHub.check(after: installed) else {
          checking = false
          if manual {
            alert("Установлена версия \(installed). Более новых стабильных выпусков на GitHub нет.")
          }
          return
        }
        guard manual || automatic else {
          checking = false
          return
        }
        guard
          Bundle.main.bundleURL.path.hasPrefix("/Applications/")
            || Bundle.main.bundleURL.path.hasPrefix(NSHomeDirectory() + "/Applications/")
        else {
          checking = false
          if manual { alert("Для обновления перенеси приложение в «Программы» и открой оттуда.") }
          return
        }
        feed = try Feed(package)
        feed?.start { [weak self] link in
          DispatchQueue.main.async { self?.startSparkle(link, manual: manual) }
        }
      } catch {
        checking = false
        if manual { alert(error.localizedDescription) }
      }
    }
  }
  private func startSparkle(_ url: String?, manual: Bool) {
    feedURL = url
    do {
      guard url != nil else { throw UpdateError.unavailable }
      if !started {
        try controller.updater.start()
        started = true
      }
      if manual {
        controller.updater.checkForUpdates()
      } else {
        controller.updater.checkForUpdatesInBackground()
      }
    } catch {
      feed = nil
      checking = false
      if manual { alert(error.localizedDescription) }
    }
  }
  func updater(
    _ updater: SPUUpdater, userDidMake choice: SPUUserUpdateChoice,
    forUpdate item: SUAppcastItem, state: SPUUserUpdateState
  ) {
    if choice == .install { feed?.approveDownload() }
  }
  func feedURLString(for updater: SPUUpdater) -> String? { feedURL }
  func updater(
    _ updater: SPUUpdater, didFinishUpdateCycleFor updateCheck: SPUUpdateCheck, error: Error?
  ) {
    feed = nil
    feedURL = nil
    checking = false
  }
}
