import AppKit
import CoreImage
import CryptoKit
import UniformTypeIdentifiers

struct SQMCommand: Encodable {
  let action: String
  var down, up, overhead: Int?
  var approval: String?

  static func parse(_ body: [String: Any]) -> Self? {
    guard let action = body["action"] as? String else { return nil }
    switch action {
    case "status", "install", "remove": return Self(action: action)
    case "apply":
      guard let down = body["down"] as? Int, let up = body["up"] as? Int,
        let overhead = body["overhead"] as? Int,
        (5...1000).contains(down), (5...1000).contains(up), (0...128).contains(overhead)
      else { return nil }
      return Self(action: action, down: down, up: up, overhead: overhead)
    default: return nil
    }
  }
}
struct SQMPlan: Decodable {
  let action, wan, token: String
  let down, up, overhead: Int?

  @MainActor func approve(_ target: RouterTarget) -> Bool {
    let alert = NSAlert()
    var message = target.display + " · " + wan + "\n\n"
    switch action {
    case "install":
      alert.messageText = "Установить системные компоненты SQM?"
      message +=
        "Роутер загрузит с downloads.openwrt.org только недостающие tc-tiny, kmod-ifb, kmod-sched-core и kmod-sched-cake. Штатный apk проверит подписи индексов и целостность пакетов. Нужны 3 МиБ в overlay и 6 МиБ во временной памяти.\n\nОграничения скорости останутся выключенными. Пакеты останутся в системе после удаления SQM и при обрыве связи."
    case "apply":
      guard let down, let up else { return false }
      alert.messageText = "Применить очереди CAKE?"
      message +=
        "Приём · \(down) Мбит/с. Отдача · \(up) Мбит/с. Накладные расходы · \(overhead ?? 0) байт на пакет.\n\nИзменение коснётся всей сети и сохранится после перезагрузки. Возможны краткая пауза, снижение скорости и рост нагрузки на процессор."
    case "remove":
      alert.messageText = "Отключить и удалить SQM?"
      message +=
        "Удалим только очереди OWHome, виртуальный интерфейс owhifb и наши настройки автозапуска. Системные пакеты останутся."
    default: return false
    }
    if action != "install" {
      message +=
        "\n\nВторой вход по SSH проверит связь и состояние очередей. Без подтверждения вернём прежний режим через 35 секунд."
    }
    alert.informativeText = message
    alert.addButton(withTitle: "Отмена")
    alert.addButton(
      withTitle: action == "remove" ? "Удалить" : action == "install" ? "Установить" : "Настроить")
    return alert.runModal() == .alertSecondButtonReturn
  }
}

struct TelegramCommand: Encodable {
  struct Pair: Encodable {
    let token, code: String
    let issued: Int
  }
  struct Options: Codable {
    let topics: [String]
    let trafficGB, expires: Int
  }
  static let labels = [
    "pppoe": "Подключение WAN", "wan": "Внешний адрес", "dns": "DNS", "serviceup": "Служба восстановлена",
    "servicedown": "Сбой службы", "serviceoff": "Служба выключена", "cpu": "Процессор", "temp": "Температура",
    "ram": "Память", "device": "Новое устройство", "boot": "Запуск мониторинга",
    "traffic": "Объём WAN", "soon": "Подписка истекает через три дня", "expired": "Подписка истекла",
  ]
  let action: String
  var pair: Pair?
  var options: Options?
  var approval: String?

  static func parse(_ body: [String: Any]) -> Self? {
    guard let action = body["action"] as? String else { return nil }
    let keys: Set<String> = action == "apply" ? ["op", "action", "options"] : ["op", "action"]
    guard Set(body.keys).isSubset(of: keys) else { return nil }
    switch action {
    case "pair", "status", "restart", "test", "remove": return Self(action: action)
    case "apply":
      guard let data = body["options"] as? [String: Any], data.count == 3,
        let topics = data["topics"] as? [String],
        Set(topics).count == topics.count, topics.allSatisfy({ labels[$0] != nil }),
        let traffic = data["trafficGB"] as? Int, (0...100000).contains(traffic),
        let expires = data["expires"] as? Int, (0...4_102_444_800).contains(expires)
      else { return nil }
      return Self(
        action: action, options: Options(topics: topics, trafficGB: traffic, expires: expires))
    default: return nil
    }
  }
  @MainActor mutating func collect(_ target: RouterTarget) -> String? {
    let code = UUID().uuidString.lowercased().replacingOccurrences(of: "-", with: "")
    let issued = Int(Date().timeIntervalSince1970)
    let alert = NSAlert()
    alert.messageText = "Привязать отдельного бота Telegram"
    alert.informativeText =
      target.display
      + "\n\nСоздай отдельного бота у @BotFather. В течение пяти минут отправь своему боту в личном чате команду из первого поля. Во второе поле вставь токен бота. Не отправляй токен в чат.\n\nРоутер проверит одноразовый код в последних доступных сообщениях только после подтверждения плана."
    let command = NSTextField(string: "/start " + code)
    command.font = .monospacedSystemFont(ofSize: 13, weight: .medium)
    command.isEditable = false
    command.isSelectable = true
    let field = NSSecureTextField()
    field.placeholderString = "Токен бота от @BotFather"
    let fields = NSStackView(views: [command, field])
    fields.orientation = .vertical
    fields.alignment = .leading
    fields.spacing = 10
    fields.frame = NSRect(x: 0, y: 0, width: 380, height: 60)
    for input in [command, field] {
      input.widthAnchor.constraint(equalToConstant: 380).isActive = true
    }
    alert.accessoryView = fields
    alert.addButton(withTitle: "Отмена")
    alert.addButton(withTitle: "Показать план")
    defer { field.stringValue = "" }
    guard alert.runModal() == .alertSecondButtonReturn else { return "cancelled" }
    let token = field.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
    guard token.range(of: "^[0-9]{5,14}:[A-Za-z0-9_-]{30,100}$", options: .regularExpression) != nil
    else { return "unpaired" }
    pair = Pair(token: token, code: code, issued: issued)
    return nil
  }
}
struct TelegramPlan: Decodable {
  let action, token: String
  let options: TelegramCommand.Options?
  @MainActor func approve(_ target: RouterTarget) -> Bool {
    let alert = NSAlert()
    var body = target.display + "\n\n"
    var title = "Подтвердить"
    switch action {
    case "pair":
      alert.messageText = "Установить службу и проверить привязку?"
      body +=
        "Нужны по 12 МиБ на overlay и в /tmp, 48 МиБ доступной ОЗУ. Проверим программу из приложения и подключимся повторно по SSH. Роутер обратится к api.telegram.org напрямую. Токен и номер чата сохранятся на роутере с доступом только для root. Не используй бота с чужой перепиской.\n\nСлужба запустится вместе с роутером. Привязка не отправляет сообщений. События выбираются отдельно."
      title = "Привязать"
    case "apply":
      guard let options else { return false }
      alert.messageText = "Сохранить уведомления?"
      body +=
        options.topics.isEmpty
        ? "Выключим автоматические уведомления."
        : "Категории · "
          + options.topics.compactMap { TelegramCommand.labels[$0] }.joined(separator: ", ") + "."
      if options.topics.contains("traffic") {
        body += "\nОбъём WAN за месяц · \(options.trafficGB) ГБ."
      }
      if options.topics.contains("soon") || options.topics.contains("expired") {
        body +=
          "\nСрок · "
          + Date(timeIntervalSince1970: Double(options.expires)).formatted(
            date: .abbreviated, time: .shortened)
      }
      if options.topics.contains("dns") || options.topics.contains("wan") {
        body +=
          "\nКаждые 30 секунд роутер проверит 1.1.1.1 через ping. При выборе DNS он также проверит example.com."
      }
      body +=
        "\n\nУведомления уходят через Telegram при выключенном Mac. Изменения вступят в силу в следующем цикле проверки."
    case "test":
      alert.messageText = "Отправить тестовое сообщение?"
      body +=
        "В привязанный личный чат уйдёт одно сообщение «🔔 OWHome · тестовое уведомление»."
      title = "Отправить"
    case "restart":
      alert.messageText = "Перезапустить уведомления?"
      body +=
        "Будут сброшены таймеры и очередь в памяти. Если выбран запуск мониторинга, в Telegram уйдёт уведомление."
    case "remove":
      alert.messageText = "Удалить службу Telegram?"
      body +=
        "Остановим уведомления и удалим программу, привязку, токен и настройки с роутера. Бот останется в Telegram. Для отзыва токена обратись к @BotFather."
      title = "Удалить"
    default: return false
    }
    alert.informativeText = body
    alert.addButton(withTitle: "Отмена")
    alert.addButton(withTitle: title)
    return alert.runModal() == .alertSecondButtonReturn
  }
}

struct MobileCommand: Encodable {
  let action: String
  var manage: Bool?
  var full: Bool?
  var approval: String?

  static func parse(_ body: [String: Any]) -> Self? {
    guard let action = body["action"] as? String else { return nil }
    var keys: Set<String> = ["op", "action"]
    if action == "install" {
      keys.formUnion(["manage", "full"])
      guard Set(body.keys).isSubset(of: keys),
        let choice = body["manage"] as? NSNumber, CFGetTypeID(choice) == CFBooleanGetTypeID()
      else { return nil }
      if let value = body["full"] {
        guard let full = value as? NSNumber, CFGetTypeID(full) == CFBooleanGetTypeID(),
          !full.boolValue || !choice.boolValue
        else { return nil }
        return Self(action: action, manage: choice.boolValue, full: full.boolValue)
      }
      return Self(action: action, manage: choice.boolValue)
    }
    guard ["status", "certificate", "invite", "revoke", "restart", "remove"].contains(action),
      Set(body.keys).isSubset(of: keys)
    else { return nil }
    return Self(action: action)
  }
}

struct MobilePlan: Decodable {
  let token, action, url: String
  let manage: Bool
  let full: Bool?

  @MainActor func approve(_ target: RouterTarget) -> Bool {
    guard
      url.range(of: #"^https://[0-9]{1,3}(\.[0-9]{1,3}){3}:28443$"#, options: .regularExpression)
        != nil
    else { return false }
    let alert = NSAlert()
    let scope =
      full == true
      ? "Этот iPhone получит доступ ко всем разделам, установленным расширениям и копиям настроек на роутере. Перед сетевой записью панель покажет план и дождётся подтверждения. Первичная привязка и отзыв доступа доступны на Mac."
      : manage
        ? "Телефон сможет видеть адреса устройств и названия серверов, включать и выключать службу, менять общий сервер и режимы. Ослабить защиту можно только на Mac."
        : "Телефон сможет просматривать показатели сети, IP и MAC устройств. Управление будет выключено."
    var body = target.display + "\n" + url + "\n\n"
    var button = "Подтвердить"
    switch action {
    case "install":
      alert.messageText = "Установить панель в домашней сети?"
      body +=
        scope
        + "\n\nПрограмма из приложения будет запускаться вместе с роутером. Откроем HTTPS на порту 28443 локального моста. Нужно 64 МиБ свободной памяти и по 16 МиБ в overlay и /tmp. Сертификат сайта действует 360 дней. Для смены прав или адреса установи панель заново."
      button = "Установить"
    case "certificate":
      alert.messageText = "Сохранить открытый сертификат?"
      body +=
        "Передай файл на личный iPhone напрямую и сверь отпечаток SHA-256 в настройках панели. Доверие корневому сертификату действует на всём телефоне. Ключ подписи создаётся на Mac на время установки и не сохраняется. После удаления панели удали и профиль на телефоне."
      button = "Выбрать файл"
    case "invite":
      alert.messageText = "Выдать одноразовый код на 5 минут?"
      body +=
        scope
        + "\n\nПосле ввода кода предыдущий сеанс будет закрыт. Доступ на 30 дней можно отозвать с Mac."
      button = "Показать код"
    case "restart":
      alert.messageText = "Перезапустить панель?"
      body += "Телефон ненадолго потеряет связь. Доступ сохранится."
    case "revoke":
      alert.messageText = "Отозвать доступ телефона?"
      body += "Сеанс и неиспользованный код перестанут действовать. Настройки расширений сохранятся."
      button = "Отозвать"
    case "remove":
      alert.messageText = "Удалить панель с роутера?"
      body +=
        "Закроем сеанс и локальный порт, удалим программу, ключ сайта и автозапуск. Остальные службы продолжат работать. Удали профиль с корневым сертификатом на iPhone."
      button = "Удалить"
    default: return false
    }
    alert.informativeText = body
    alert.addButton(withTitle: "Отмена")
    alert.addButton(withTitle: button)
    return alert.runModal() == .alertSecondButtonReturn
  }

  @MainActor func finish(invitation: String?, certificate: Data?, fingerprint: String?) -> String? {
    if action == "certificate" {
      guard let certificate, SecCertificateCreateWithData(nil, certificate as CFData) != nil,
        SHA256.hash(data: certificate).map({ String(format: "%02x", $0) }).joined() == fingerprint
      else { return "certificate" }
      let save = NSSavePanel()
      save.nameFieldStringValue = "OWHome.cer"
      save.allowedContentTypes = [UTType(filenameExtension: "cer") ?? .data]
      guard save.runModal() == .OK, let file = save.url else { return "cancelled" }
      do { try certificate.write(to: file, options: .atomic) } catch { return "certificate" }
    }
    if action == "invite" {
      guard let invitation,
        invitation.range(of: "^[A-Z0-9]{12}$", options: .regularExpression) != nil
      else { return "uncertain" }
      let alert = NSAlert()
      alert.messageText = "Привязка телефона"
      alert.informativeText =
        url
        + "\n\nОткрой адрес на iPhone в домашнем Wi-Fi после проверки сертификата. Добавь панель на экран «Домой». Открой её с новой иконки и введи код в течение пяти минут. Никому его не передавай."
      let stack = NSStackView()
      stack.orientation = .vertical
      stack.alignment = .centerX
      stack.spacing = 12
      var height: CGFloat = 40
      // Only the LAN address goes in the QR. The code stays in this dialog.
      if let filter = CIFilter(name: "CIQRCodeGenerator") {
        filter.setValue(Data(url.utf8), forKey: "inputMessage")
        if let ci = filter.outputImage?.transformed(by: CGAffineTransform(scaleX: 6, y: 6)),
          let cg = CIContext().createCGImage(ci, from: ci.extent)
        {
          let image = NSImageView(image: NSImage(cgImage: cg, size: ci.extent.size))
          image.wantsLayer = true
          image.layer?.backgroundColor = NSColor.white.cgColor
          let side = ci.extent.width + 32
          image.widthAnchor.constraint(equalToConstant: side).isActive = true
          image.heightAnchor.constraint(equalToConstant: side).isActive = true
          stack.addArrangedSubview(image)
          height += side + 12
        }
      }
      let code = NSTextField(
        labelWithString: stride(from: 0, to: 12, by: 4).map {
          String(invitation.dropFirst($0).prefix(4))
        }.joined(separator: " "))
      code.font = .monospacedSystemFont(ofSize: 23, weight: .semibold)
      stack.addArrangedSubview(code)
      stack.frame = NSRect(x: 0, y: 0, width: 350, height: height)
      alert.accessoryView = stack
      alert.addButton(withTitle: "Закрыть")
      alert.runModal()
    }
    return nil
  }
}
