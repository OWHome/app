import AppKit
import CryptoKit
import WebKit

private struct ExtensionCommand: Encodable {
  var action: String
  var id: String?
  var approval: String?
  var threshold: Int?
  var archive: Data?
}

private struct ExtensionConsent: Decodable {
  struct Package: Decodable {
    let name, id, version, publisher: String
    let permissions: [String]
  }
  let manifest: Package
  let fingerprint, token: String
}

private struct DNSCommand: Encodable {
  struct Config: Encodable {
    let auto: Bool
    let personal, feed: [String]
    let sources: [String: Bool]?
  }
  let action: String
  var config: Config?
  var saved: Data?
  var approval: String?
}
private struct DNSPlan: Decodable {
  let token, action: String
  let count, space: Int
  let details: String
}

private struct MeterCommand: Encodable {
  let action: String
  var approval: String?
}
private struct MeterPlan: Decodable {
  let token, action, lan: String
  let port: String?
}

private struct Connection: Encodable {
  let target: RouterTarget
  let pin: String
  let password: String
  var op: String = "read"
  var facts: String?
  var change: ExtensionCommand?
  var repository: String?
  var dns: DNSCommand?
  var service: ServiceCommand?
  var mobile: MobileCommand?
  var telegram: TelegramCommand?
  var sqm: SQMCommand?
  var meter: MeterCommand?
  var checkService: Bool?
}

private struct RouterResponse: Decodable {
  var error: String?
  var pin: String?
  var algorithm: String?
  var raw: String?
  var approval: ExtensionConsent?
  var plan: DNSPlan?
  var servicePlan: ServicePlan?
  var recoveryScope: String?
  var mobilePlan: MobilePlan?
  var invitation: String?
  var certificate: Data?
  var telegramPlan: TelegramPlan?
  var sqmPlan: SQMPlan?
  var meterPlan: MeterPlan?
  var meterUpdated: Bool?
  var downloaded: String?
  var secureCopy: Data?
  var reviewedList: Data?
  var archive: Data?
  var payload: Data?
  var presentation: [String: Any] {
    guard let payload,
      let json = try? JSONSerialization.jsonObject(with: payload) as? [String: Any]
    else { return [:] }
    return json.filter {
      ["extensions", "panel", "available", "dns", "service", "sqm", "telegram", "mobile", "prediction", "diagnostic"]
        .contains($0.key)
    }
  }
}

private enum RouterHelper {
  // Both streams are anonymous. No password in argv, environment or logs.
  static func call(_ request: Connection) async -> RouterResponse {
    await Task.detached(priority: .userInitiated) {
      let process = Process()
      let input = Pipe()
      let output = Pipe()
      process.executableURL = Bundle.main.url(forAuxiliaryExecutable: "RouterHost")
      process.environment = [
        "PATH": "/usr/bin:/bin", "HOME": FileManager.default.homeDirectoryForCurrentUser.path,
      ]
      process.standardInput = input
      process.standardOutput = output
      process.standardError = FileHandle.nullDevice
      do {
        var bytes = try JSONEncoder().encode(request)
        defer { bytes.resetBytes(in: bytes.indices) }
        try process.run()
        try input.fileHandleForWriting.write(contentsOf: bytes)
        try input.fileHandleForWriting.close()
        let data = try output.fileHandleForReading.readToEnd() ?? Data()
        process.waitUntilExit()
        if process.terminationStatus == 0 {
          var response = try JSONDecoder().decode(RouterResponse.self, from: data)
          response.payload = data
          return response
        }
      } catch {
        if process.isRunning { process.terminate() }
      }
      return RouterResponse(error: "helper")
    }.value
  }
}

@MainActor
final class RouterBridge: NSObject, WKScriptMessageHandlerWithReply {
  private let index: URL
  private let defaults = UserDefaults.standard
  private var connection: Connection?
  private var facts = ""
  private func capabilities(_ raw: String) -> String {
    raw.split(separator: "\n").filter {
      $0.hasPrefix("arch\t") || $0.hasPrefix("firmware\t") || $0.hasPrefix("service\t")
    }
    .joined(separator: "\n")
  }
  private var generation = 0
  private var busy = false

  init(index: URL) { self.index = index }

  // Accept one bounded payload, never a path or a grant supplied by the page.
  // The helper verifies the signed archive before native permission review.
  static func extensionArchive(_ value: Any?) -> Data? {
    guard let encoded = value as? String, (1...524288).contains(encoded.utf8.count),
      let data = Data(base64Encoded: encoded), (1...393216).contains(data.count)
    else { return nil }
    return data
  }

  static func trusted(_ url: URL?, index: URL) -> Bool {
    guard let url, url.isFileURL, url.host?.isEmpty != false, url.query == nil, url.fragment == nil
    else { return false }
    return url.standardizedFileURL.path == index.standardizedFileURL.path
  }

  func userContentController(
    _ userContentController: WKUserContentController,
    didReceive message: WKScriptMessage, replyHandler: @escaping (Any?, String?) -> Void
  ) {
    guard message.frameInfo.isMainFrame,
      Self.trusted(message.frameInfo.request.url, index: index),
      Self.trusted(message.webView?.url, index: index),
      let body = message.body as? [String: Any], let op = body["op"] as? String
    else {
      replyHandler(nil, "denied")
      return
    }
    if op == "disconnect" {
      generation += 1
      connection = nil
      facts = ""
      replyHandler([:], nil)
      return
    }
    guard !busy else {
      replyHandler(["error": "busy"], nil)
      return
    }
    busy = true
    let ticket = generation
    Task {
      defer { busy = false }
      let result = await perform(op, body, ticket)
      replyHandler(ticket == generation ? result : ["error": "cancelled"], nil)
    }
  }

  private func target(from body: [String: Any]) -> RouterTarget? {
    guard let host = body["host"] as? String, let user = body["user"] as? String,
      let port = body["port"] as? Int, (1...65535).contains(port),
      (1...253).contains(host.utf8.count), (1...32).contains(user.utf8.count)
    else { return nil }
    return RouterTarget(host: host.lowercased(), port: port, user: user)
  }

  private func perform(_ op: String, _ body: [String: Any], _ ticket: Int) async -> [String: Any] {
    switch op {
    case "guide":
      let files = ["agent":"OWHome-AGENTS.md","example":"manifest.json","pack":"pack.mjs"]
      guard let kind = body["kind"] as? String, let filename = files[kind],
        let data = try? Data(contentsOf: index.deletingLastPathComponent().appendingPathComponent(filename))
      else { return ["error":"invalid"] }
      let panel = NSSavePanel()
      panel.nameFieldStringValue = filename
      panel.canCreateDirectories = true
      guard panel.runModal() == .OK, let url = panel.url else { return ["error":"cancelled"] }
      do { try data.write(to:url, options: .atomic) } catch { return ["error":"storage"] }
      return [:]
    case "last":
      return defaults.dictionary(forKey: "lastTarget") ?? [:]
    case "forget":
      guard let target = target(from: body) else { return ["error": "invalid"] }
      do {
        try RouterLogin(directory: RouterLogin.storage, target: target, pin: "").forget()
        if connection?.target == target { connection = nil }
        return [:]
      } catch { return ["error": "storage"] }
    case "connect":
      guard let target = target(from: body) else { return ["error": "invalid"] }
      connection = nil
      facts = ""
      let probe = await RouterHelper.call(
        Connection(target: target, pin: "", password: "", op: "probe"))
      guard ticket == generation else { return ["error": "cancelled"] }
      guard let pin = probe.pin, let algorithm = probe.algorithm else {
        return ["error": probe.error ?? "offline"]
      }
      let key = "trusted." + target.hostID
      if let trusted = defaults.string(forKey: key) {
        guard trusted == pin else { return ["error": "changed"] }
      } else {
        guard confirm(target, algorithm, pin) else { return ["error": "cancelled"] }
        defaults.set(pin, forKey: key)
      }
      let login = RouterLogin(directory: RouterLogin.storage, target: target, pin: pin)
      var remember = false
      let secret: String
      if body["replace"] as? Bool != true, let saved = try? login.read() {
        secret = saved
      } else {
        guard let input = prompt(target, failed: login.exists) else {
          return ["error": "cancelled"]
        }
        secret = input.0
        remember = input.1
      }
      guard ticket == generation else { return ["error": "cancelled"] }
      let session = Connection(target: target, pin: pin, password: secret)
      let response = await RouterHelper.call(session)
      guard ticket == generation else { return ["error": "cancelled"] }
      guard let raw = response.raw else { return ["error": response.error ?? "offline"] }
      connection = session
      facts = capabilities(raw)
      defaults.set(
        ["host": target.host, "port": target.port, "user": target.user], forKey: "lastTarget")
      var result = response.presentation
      result["raw"] = raw
      result["scope"] = target.accountID
      do {
        if remember {
          try login.save(secret)
        } else if body["replace"] as? Bool == true {
          try login.forget()
        }
      } catch { result["warning"] = "storage" }
      return result
    case "refresh":
      guard let connection else { return ["error": "disconnected"] }
      let response = await RouterHelper.call(connection)
      if let error = response.error {
        if error == "changed" || error == "auth" { self.connection = nil }
        return ["error": error]
      }
      facts = capabilities(response.raw ?? "")
      var result = response.presentation
      result["raw"] = response.raw ?? ""
      return result
    case "diagnose":
      guard var session = connection, let checkService = body["checkService"] as? Bool else {
        return ["error": "denied"]
      }
      let alert = NSAlert()
      alert.messageText = "Проверить связь с роутера?"
      alert.informativeText =
        session.target.display
        + "\n\nОтправим по три ping на шлюз и 1.1.1.1 и проверим ответ DNS на example.com."
        + (checkService ? " Если служба активна, дополнительно проверим DNS через неё." : "")
        + " Провайдер увидит контрольный трафик. Настройки и режимы устройств сохранятся."
      alert.addButton(withTitle: "Отмена")
      alert.addButton(withTitle: "Проверить")
      guard alert.runModal() == .alertSecondButtonReturn, generation == ticket else {
        return ["error": "cancelled"]
      }
      session.op = "diagnose"
      session.checkService = checkService
      let result = await RouterHelper.call(session)
      if let error = result.error { return ["error": error] }
      return result.presentation
    case "mobile":
      guard var session = connection, let command = MobileCommand.parse(body) else {
        return ["error": "denied"]
      }
      session.op = "mobile"
      session.mobile = command
      var response = await RouterHelper.call(session)
      guard generation == ticket else { return ["error": "cancelled"] }
      if command.action != "status" {
        guard let plan = response.mobilePlan, plan.action == command.action,
          command.manage == nil || command.manage == plan.manage,
          command.full == nil || command.full == (plan.full ?? false)
        else {
          return ["error": response.error ?? "denied"]
        }
        guard plan.approve(session.target), generation == ticket else {
          return ["error": "cancelled"]
        }
        session.mobile?.approval = plan.token
        response = await RouterHelper.call(session)
        guard generation == ticket else { return ["error": "cancelled"] }
        if let error = response.error { return ["error": error] }
        let state = response.presentation["mobile"] as? [String: Any]
        if let error = plan.finish(
          invitation: response.invitation, certificate: response.certificate,
          fingerprint: state?["ca"] as? String)
        {
          return ["error": error]
        }
      }
      if let error = response.error { return ["error": error] }
      return response.presentation
    case "telegram":
      guard var session = connection, var command = TelegramCommand.parse(body) else {
        return ["error": "denied"]
      }
      if command.action == "pair", let error = command.collect(session.target) {
        return ["error": error]
      }
      guard generation == ticket else { return ["error": "cancelled"] }
      session.op = "telegram"
      session.telegram = command
      var response = await RouterHelper.call(session)
      guard generation == ticket else { return ["error": "cancelled"] }
      if command.action != "status" {
        guard let plan = response.telegramPlan, plan.action == command.action else {
          return ["error": response.error ?? "denied"]
        }
        guard plan.approve(session.target), generation == ticket else {
          return ["error": "cancelled"]
        }
        session.telegram?.approval = plan.token
        response = await RouterHelper.call(session)
      }
      if let error = response.error { return ["error": error] }
      return response.presentation
    case "sqm":
      guard var session = connection, let command = SQMCommand.parse(body) else {
        return ["error": "denied"]
      }
      session.op = "sqm"
      session.sqm = command
      var response = await RouterHelper.call(session)
      guard ticket == generation else { return ["error": "cancelled"] }
      if command.action != "status" {
        guard let plan = response.sqmPlan, plan.action == command.action else {
          return ["error": response.error ?? "denied"]
        }
        guard plan.approve(session.target), ticket == generation else {
          return ["error": "cancelled"]
        }
        session.sqm?.approval = plan.token
        response = await RouterHelper.call(session)
      }
      if let error = response.error { return ["error": error] }
      return response.presentation
    case "meter":
      guard var session = connection, let action = body["action"] as? String,
        ["install", "restart", "remove"].contains(action)
      else { return ["error": "denied"] }
      session.op = "meter"
      session.meter = MeterCommand(action: action)
      let response = await RouterHelper.call(session)
      guard ticket == generation else { return ["error": "cancelled"] }
      guard let plan = response.meterPlan, plan.action == action else {
        return ["error": response.error ?? "denied"]
      }
      let prompt = NSAlert()
      let removing = action == "remove"
      prompt.messageText =
        removing
        ? "Удалить счётчики и накопленные объёмы?"
        : action == "restart" ? "Перезапустить счётчики?" : "Включить учёт трафика?"
      let info: String
      if removing {
        info = "Удалятся только служба учёта, её счётчики и статистика OWHome. Восстановить эти объёмы будет нельзя."
      } else if let port = plan.port {
        info = "Роутер будет считать общий трафик порта \(port) раз в 30 секунд без разбивки по устройствам. Ускорение останется без изменений. Служба запускается при загрузке. Сводка записывается во флеш раз в 6 часов."
      } else {
        info = "Роутер раз в 30 секунд считает байты WAN и объёмы по MAC на интерфейсе \(plan.lan). Адреса сайтов и запросы не сохраняются. Сводка записывается во флеш раз в 6 часов. График за час хранится в ОЗУ. Служба запускается при загрузке, даже когда Mac выключен."
      }
      prompt.informativeText =
        session.target.display + "\n\n" + info
        + "\n\nПроверим связь через отдельный вход по SSH. Без подтверждения пробное изменение отменится через 35 секунд."
      prompt.addButton(withTitle: "Отмена")
      prompt.addButton(
        withTitle: removing ? "Удалить" : action == "restart" ? "Перезапустить" : "Настроить")
      guard prompt.runModal() == .alertSecondButtonReturn, ticket == generation else {
        return ["error": "cancelled"]
      }
      session.meter?.approval = plan.token
      let result = await RouterHelper.call(session)
      guard result.meterUpdated == true else { return ["error": result.error ?? "uncertain"] }
      return ["meterUpdated": true]
    case "service":
      guard var session = connection else { return ["error": "disconnected"] }
      guard var op = ServiceCommand.parse(body) else { return ["error": "denied"] }
      session.op = "service"
      if op.action == "updateRU" {
        let prompt = NSAlert()
        prompt.messageText = "Загрузить расширенный список RU?"
        prompt.informativeText =
          "Этот Mac обратится к raw.githubusercontent.com. Скачаем зафиксированную версию списка доменов и проверим SHA-256. Перед применением покажем отдельный план."
        prompt.addButton(withTitle: "Отмена")
        prompt.addButton(withTitle: "Загрузить")
        guard prompt.runModal() == .alertSecondButtonReturn, ticket == generation else {
          return ["error": "cancelled"]
        }
        session.service = ServiceCommand(action: "fetchRU")
        let result = await RouterHelper.call(session)
        guard let data = result.reviewedList, data.count <= 49152 else {
          return ["error": result.error ?? "routeCatalog"]
        }
        op.saved = data
      }
      if op.action == "import", let source = body["source"] as? String {
        if let error = op.collect(source) { return ["error": error] }
        guard ticket == generation else { return ["error": "cancelled"] }
        if op.action == "subscription" {
          session.service = op
          let loaded = await RouterHelper.call(session)
          guard let body = loaded.downloaded else {
            return ["error": loaded.error ?? "subscription"]
          }
          op.action = "import"
          op.text = body
          op.expectedHost = nil
        }
      }
      guard ticket == generation else { return ["error": "cancelled"] }
      return await applyService(op, session, ticket)
    case "backups":
      guard let session = connection else { return ["error": "disconnected"] }
      return await backups(body, session, ticket)
    case "dns":
      guard let session = connection else { return ["error": "disconnected"] }
      return await filterDNS(body, session, ticket)
    case "extensions":
      guard let session = connection else { return ["error": "disconnected"] }
      return await manage(body, session, ticket)
    default: return ["error": "denied"]
    }
  }

  private func vault(_ purpose: Vault.Purpose, _ session: Connection, scope: String? = nil) -> Vault {
    Vault(directory: Vault.recovery, target: session.target, pin: session.pin, purpose: purpose, serviceScope: scope)
  }

  private func backups(_ body: [String: Any], _ session: Connection, _ ticket: Int) async
    -> [String: Any]
  {
    // Resolve the original encrypted backup namespace from a verified package.
    // It is never supplied by the WebView.
    var request = Connection(target: session.target, pin: session.pin, password: "", op: "extensions", facts: facts)
    request.change = ExtensionCommand(action: "list")
    let info = await RouterHelper.call(request)
    guard generation == ticket else { return ["error": "cancelled"] }
    guard info.error == nil else { return ["error": "backupStorage"] }
    let scope = info.recoveryScope
    func inventory() -> [String: Any] {
      var copies = [String: Double]()
      for kind in [Vault.Purpose.dns, .service, .previousService, .previousDNS] {
        if (kind == .service || kind == .previousService) && scope == nil { continue }
        copies[kind.rawValue] = vault(kind, session, scope: scope).timestamp
      }
      return ["copies": copies]
    }
    guard let action = body["action"] as? String else { return ["error": "denied"] }
    if action == "status" { return inventory() }
    guard let name = body["copy"] as? String, let kind = Vault.Purpose(rawValue: name),
      kind != .login
    else { return ["error": "denied"] }
    let service = kind == .service || kind == .previousService
    guard !service || scope != nil else { return ["error": "denied"] }
    let store = vault(kind, session, scope: scope)
    let automatic = kind == .previousService || kind == .previousDNS
    let label = service ? "службы" : "DNS"
    if action == "recover" {
      guard var clear = try? store.open() else { return ["error": "backupInvalid"] }
      defer { clear.resetBytes(in: clear.indices) }
      let result: [String: Any]
      if service {
        result = await applyService(
          ServiceCommand(action: "recover", saved: clear), session, ticket, preserveSource: automatic)
      } else {
        result = await filterDNS(
          ["action": "recover"], session, ticket, saved: clear, preserveSource: automatic)
      }
      guard result["error"] == nil else { return result }
      return inventory()
    }
    guard action == "delete" || (action == "save" && !automatic) else { return ["error": "denied"] }
    let alert = NSAlert()
    let title = automatic ? "автоматическую копию" : "ручную копию"
    let removing = action == "delete"
    alert.messageText = removing ? "Удалить \(title) \(label)?" : "Сохранить \(title) \(label)?"
    let includes =
      service
      ? "Профили с ключами, режимы устройств, маршруты и состояние службы."
      : "Фильтр рекламы, база и личные блокировки."
    alert.informativeText =
      session.target.display + "\n\n"
      + (removing
        ? "Файл на этом Mac будет удалён безвозвратно. Роутер не изменится."
        : includes
          + " Зашифрованный файл доступен в этой учётной записи Mac для того же адреса и ключа SSH. Предыдущая ручная копия этого раздела заменится.")
    alert.addButton(withTitle: "Отмена")
    alert.addButton(withTitle: removing ? "Удалить" : "Сохранить")
    guard ticket == generation, alert.runModal() == .alertSecondButtonReturn, ticket == generation
    else { return ["error": "cancelled"] }
    do {
      if removing {
        try store.forget()
      } else {
        var request = session
        if service {
          request.op = "service"
          request.service = ServiceCommand(action: "backup")
        } else {
          request.op = "dns"
          request.dns = DNSCommand(action: "backup")
        }
        let result = await RouterHelper.call(request)
        guard generation == ticket else { return ["error": "cancelled"] }
        guard var clear = result.secureCopy else { return ["error": result.error ?? "noConfig"] }
        defer { clear.resetBytes(in: clear.indices) }
        try store.save(clear)
      }
      return inventory()
    } catch { return ["error": "backupStorage"] }
  }

  private func applyService(
    _ op: ServiceCommand, _ input: Connection, _ ticket: Int, preserveSource: Bool = false
  ) async -> [String: Any] {
    var session = input
    session.op = "service"
    session.service = op
    var response = await RouterHelper.call(session)
    if let plan = response.servicePlan {
      guard ticket == generation, plan.approve(op, session.target, preserveSource: preserveSource),
        ticket == generation
      else {
        return ["error": "cancelled"]
      }
      if op.action == "remove" || (op.action == "recover" && !plan.download && !preserveSource) {
        guard let clear = response.secureCopy else { return ["error": "noConfig"] }
        do { try vault(.previousService, session, scope: plan.recoveryScope).save(clear) } catch {
          return ["error": "backupStorage"]
        }
      }
      session.service?.approval = plan.token
      response = await RouterHelper.call(session)
      if response.error == "helper" {
        return ["error": op.action == "checkGuard" ? "probeFailed" : "uncertain"]
      }
    }
    if let error = response.error { return ["error": error] }
    return response.presentation

  }
  private func filterDNS(
    _ body: [String: Any], _ session: Connection, _ ticket: Int, saved: Data? = nil,
    preserveSource: Bool = false
  ) async
    -> [String: Any]
  {
    guard let action = body["action"] as? String,
      ["status", "apply", "restore", "remove", "refresh"].contains(action)
        || (action == "recover" && saved != nil)
    else { return ["error": "denied"] }
    var request = session
    request.op = "dns"
    request.dns = DNSCommand(action: action, saved: saved)
    if action == "apply" {
      guard let fields = body["config"] as? [String: Any], let auto = fields["auto"] as? Bool,
        let personal = fields["personal"] as? [String], let feed = fields["feed"] as? [String],
        (personal + feed).reduce(0, { $0 + $1.utf8.count + 3 }) <= 512 * 1024,
        fields["sources"] == nil || fields["sources"] is [String: Bool]
      else { return ["error": "domain"] }
      request.dns?.config = DNSCommand.Config(
        auto: auto, personal: personal, feed: feed, sources: fields["sources"] as? [String: Bool])
    }
    var response = await RouterHelper.call(request)
    if let plan = response.plan {
      guard ticket == generation, plan.action == action, action != "status" else {
        return ["error": "cancelled"]
      }
      let alert = NSAlert()
      alert.messageText =
        action == "remove"
        ? "Снять блокировки DNS?"
        : action == "restore" ? "Восстановить предыдущие правила?" : "Настроить фильтрацию DNS?"
      var operation =
        action == "remove"
        ? "Будут удалены правила, копия и автозапуск OWHome."
        : "Локальных правил · \(plan.count). \(plan.details) Нужно не менее \(plan.space) КиБ свободного места с запасом. Сохраним предыдущее состояние."
      if action == "recover" { alert.messageText = "Вернуть правила DNS с этого Mac?" }
      if response.secureCopy != nil && !preserveSource {
        operation +=
          " Сохраним текущие правила в зашифрованной автоматической копии на этом Mac. Она заменит предыдущую автоматическую копию."
      }
      alert.informativeText = """
        \(session.target.display)
        \(operation)

        Перезапуск dnsmasq может ненадолго прервать DNS и DHCP во всей сети. Меняются только файлы OWHome и его ссылка автозапуска.

        Новый сеанс проверит SSH, LAN, WAN и DNS. Без подтверждения пробные правила отменятся через 40 секунд. Не отключай питание.
        """
      alert.addButton(withTitle: "Отмена")
      alert.addButton(
        withTitle: action == "remove"
          ? "Снять блокировки" : action == "restore" ? "Восстановить" : "Настроить")
      guard alert.runModal() == .alertSecondButtonReturn, ticket == generation else {
        return ["error": "cancelled"]
      }
      if action == "remove" && response.secureCopy == nil { return ["error": "noConfig"] }
      if !preserveSource, let clear = response.secureCopy {
        do { try vault(.previousDNS, session).save(clear) } catch {
          return ["error": "backupStorage"]
        }
      }
      request.dns?.approval = plan.token
      response = await RouterHelper.call(request)
      if response.error == "helper" { return ["error": "uncertain"] }
    }
    if let error = response.error { return ["error": error] }
    return response.presentation
  }

  private func manage(_ body: [String: Any], _ session: Connection, _ ticket: Int) async -> [String:
    Any]
  {
    guard let action = body["action"] as? String,
      ["install", "file", "github", "panel", "check", "enable", "disable", "remove", "rollback", "threshold"]
        .contains(action)
    else { return ["error": "denied"] }
    var change = ExtensionCommand(action: action, id: body["id"] as? String)
    var request = Connection(
      target: session.target, pin: session.pin, password: "", op: "extensions", facts: facts)
    switch action {
    case "file":
      guard let data = Self.extensionArchive(body["archive"]) else { return ["error": "archive"] }
      change.archive = data
      change.action = "install"
    case "github":
      guard let address = body["repository"] as? String, (1...180).contains(address.utf8.count)
      else { return ["error": "source"] }
      request.repository = address
      change.action = "install"
    case "threshold":
      guard let value = body["threshold"] as? Int, (1...95).contains(value) else {
        return ["error": "invalid"]
      }
      change.threshold = value
    case "remove", "disable":
      let alert = NSAlert()
      alert.messageText =
        action == "disable" ? "Отключить расширение?" : "Удалить расширение с Mac?"
      alert.informativeText =
        "Настройки сохранятся. Изменения на роутере продолжат действовать. Для их отмены сначала выполни восстановление в разделе расширения."
      alert.addButton(withTitle: "Отмена")
      alert.addButton(withTitle: action == "disable" ? "Отключить" : "Удалить")
      guard alert.runModal() == .alertSecondButtonReturn else { return ["error": "cancelled"] }
    default: break
    }
    guard generation == ticket else { return ["error": "cancelled"] }
    request.change = change
    var response = await RouterHelper.call(request)
    if let consent = response.approval {
      guard generation == ticket, authorize(consent, rollback: action == "rollback"),
        generation == ticket
      else { return ["error": "cancelled"] }
      request.repository = nil
      request.change?.approval = consent.token
      request.change?.archive = response.archive
      response = await RouterHelper.call(request)
    }
    if let error = response.error { return ["error": error] }
    return response.presentation
  }

  private func authorize(_ consent: ExtensionConsent, rollback: Bool) -> Bool {
    let m = consent.manifest
    let alert = NSAlert()
    let names = [
      "metrics.read": "Сводные показатели", "storage.private": "Собственные настройки",
      "mobile.manage":
        "Локальная панель по HTTPS, привязка телефона и отзыв доступа. Режим доступа выбирается отдельно.",
      "notifications.telegram": "Привязка личного чата и отправка выбранных уведомлений с роутера",
      "sqm.manage":
        "Установка компонентов и управление очередями трафика по отдельному подтверждению",
      "service.manage": "Импорт профилей, управление службой и проверка связи на роутере",
      "policy.protect": "Защита выбранных устройств с отдельным подтверждением",
      "policy.route": "Маршруты и исключения для доменов",
      "dns.block": "План блокировки DNS с отдельным подтверждением на роутере",
    ]
    let rights = m.permissions.map { names[$0] ?? $0 }.joined(separator: "\n• ")
    alert.messageText = "\(m.name) · \(m.version)"
    var text = "\(m.id)\nИздатель · \(m.publisher)\n\nЗапрошенные права\n• \(rights)"
    if m.publisher == "home" {
 text += "\n\nПодпись OWHome проверена. Установка расширения не меняет настройки роутера."
 } else if !consent.fingerprint.isEmpty {
      text +=
        "\n\nСверь SHA-256 ключа издателя с независимым источником. Этот ключ будет закреплён за издателем."
      let field = NSTextField(labelWithString: consent.fingerprint)
      field.font = .monospacedSystemFont(ofSize: 12, weight: .medium)
      field.isSelectable = true
      field.sizeToFit()
      alert.accessoryView = field
    } else {
      text += "\n\nВстроенное расширение OWHome. Установка на Mac не меняет роутер."
    }
    alert.informativeText = text
    alert.addButton(withTitle: "Отмена")
    alert.addButton(
      withTitle: rollback
        ? "Откатить" : m.publisher == "home" ? "Установить" : "Доверять и установить")
    return alert.runModal() == .alertSecondButtonReturn
  }

  private func confirm(_ target: RouterTarget, _ algorithm: String, _ pin: String) -> Bool {
    let alert = NSAlert()
    alert.messageText = "Сверь ключ роутера"
    alert.informativeText =
      "\(target.display) · \(algorithm)\n\nСравни отпечаток с ключом из доверенного источника. Если не уверен, отмени подключение. Пароль ещё не отправлен."
    let label = NSTextField(labelWithString: pin)
    label.font = .monospacedSystemFont(ofSize: 13, weight: .medium)
    label.isSelectable = true
    label.sizeToFit()
    alert.accessoryView = label
    alert.addButton(withTitle: "Отмена")
    alert.addButton(withTitle: "Отпечаток совпадает")
    return alert.runModal() == .alertSecondButtonReturn
  }

  private func prompt(_ target: RouterTarget, failed: Bool) -> (String, Bool)? {
    let alert = NSAlert()
    alert.messageText = "Вход на роутер"
    alert.informativeText =
      target.display + "\nВведи пароль учётной записи OpenWrt, указанной в параметрах SSH. Для root обычно используется пароль входа в LuCI.\n" + (failed ? "Введи пароль заново. " : "")
      + (SecureEnclave.isAvailable
        ? "Сохранённым паролем сможет пользоваться любой, у кого есть доступ к разблокированной учётной записи Mac."
        : "Secure Enclave недоступен. Пароль действует только в этом сеансе.")
    let box = NSView(frame: NSRect(x: 0, y: 0, width: 350, height: 68))
    let field = NSSecureTextField(frame: NSRect(x: 0, y: 38, width: 350, height: 25))
    field.placeholderString = "Пароль SSH"
    let remember = NSButton(
      checkboxWithTitle: "Запомнить пароль на этом Mac", target: nil, action: nil)
    remember.isEnabled = SecureEnclave.isAvailable
    remember.frame = NSRect(x: 0, y: 4, width: 350, height: 22)
    box.addSubview(field)
    box.addSubview(remember)
    alert.accessoryView = box
    alert.addButton(withTitle: "Подключиться")
    alert.addButton(withTitle: "Отмена")
    alert.window.initialFirstResponder = field
    defer { field.stringValue = "" }
    guard alert.runModal() == .alertFirstButtonReturn else { return nil }
    return (field.stringValue, remember.state == .on)
  }
}
