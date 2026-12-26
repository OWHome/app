import AppKit
import Foundation

struct ServiceCommand: Encodable {
  struct Rule: Codable {
    let domain: String
    let exact: Bool
    let action: String
  }
  struct Routes: Codable {
    let split: Bool
    let rules: [Rule]
  }
  var action: String
  var text: String?
  var saved: Data?
  var expectedHost: String?
  var refresh: Bool?
  var approval: String?
  var mac: String?
  var domain: String?
  var mode: String?
  var routes: Routes?
  var index: Int?

  // Never deserialize a request or an approval token from the WebView.
  static func parse(_ body: [String: Any]) -> Self? {
    guard let action = body["action"] as? String else { return nil }
    var op = Self(action: action)
    switch action {
    case "updateRU", "builtinRU", "status", "repair", "restart", "remove", "restore", "start",
      "stop":
      break
    case "select", "forget":
      guard let i = body["index"] as? Int, (0..<32).contains(i) else { return nil }
      op.index = i
    case "pin":
      guard let mac = body["mac"] as? String, mac.utf8.count == 17,
        mac.range(of: "^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$", options: .regularExpression) != nil,
        let number = body["index"] as? NSNumber, CFGetTypeID(number) != CFBooleanGetTypeID(),
        let i = body["index"] as? Int, (-1..<32).contains(i)
      else { return nil }
      op.mac = mac
      op.index = i
    case "checkGuard":
      guard let mac = body["mac"] as? String, mac.utf8.count == 17,
        mac.range(of: "^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$", options: .regularExpression) != nil
      else { return nil }
      op.mac = mac
    case "predict":
      guard let mac = body["mac"] as? String, mac.utf8.count == 17,
        let domain = body["domain"] as? String, (1...253).contains(domain.utf8.count)
      else { return nil }
      op.mac = mac
      op.domain = domain
    case "device":
      guard let mac = body["mac"] as? String, mac.utf8.count == 17,
        let mode = body["mode"] as? String, ["direct", "service", "guard", "strict"].contains(mode)
      else { return nil }
      op.mac = mac
      op.mode = mode
    case "routes":
      guard let fields = body["routes"] as? [String: Any],
        let data = try? JSONSerialization.data(withJSONObject: fields), data.count <= 65536,
        let routes = try? JSONDecoder().decode(Routes.self, from: data),
        routes.rules.count <= 128,
        routes.rules.allSatisfy({
          $0.domain.utf8.count <= 253 && ["direct", "service", "block"].contains($0.action)
        })
      else { return nil }
      op.routes = routes
    case "import":
      guard let source = body["source"] as? String,
        ["file", "key", "subscription"].contains(source)
      else { return nil }
    default: return nil
    }
    return op
  }

  @MainActor
  mutating func collect(_ source: String) -> String? {
    if source == "file" {
      let picker = NSOpenPanel()
      picker.title = "Выбери текстовый список профилей"
      picker.canChooseDirectories = false
      picker.allowsMultipleSelection = false
      guard picker.runModal() == .OK, let url = picker.url else { return "cancelled" }
      guard let values = try? url.resourceValues(forKeys: [.fileSizeKey, .isRegularFileKey]),
        values.isRegularFile == true, let size = values.fileSize, (1...524288).contains(size),
        let handle = try? FileHandle(forReadingFrom: url)
      else { return "profile" }
      defer { try? handle.close() }
      guard var data = try? handle.read(upToCount: 524289), data.count == size else {
        return "profile"
      }
      defer { data.resetBytes(in: data.indices) }
      guard let content = String(data: data, encoding: .utf8) else { return "profile" }
      text = content
      return nil
    }
    let subscription = source == "subscription"
    let prompt = NSAlert()
    prompt.messageText = subscription ? "Загрузить HTTPS-подписку" : "Добавить профиль"
    prompt.informativeText =
      subscription
      ? "Ссылка не сохранится. Для обновления введи её повторно. Перед загрузкой проверь адрес сервиса."
      : "Вставь ключ подключения в формате, который поддерживает расширение. Профиль будет записан на роутер только после подтверждения плана."
    let field = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 380, height: 26))
    field.placeholderString = subscription ? "https://…" : "Ключ подключения"
    prompt.accessoryView = field
    prompt.addButton(withTitle: "Продолжить")
    prompt.addButton(withTitle: "Отмена")
    prompt.window.initialFirstResponder = field
    defer { field.stringValue = "" }
    guard prompt.runModal() == .alertFirstButtonReturn else { return "cancelled" }
    let input = field.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
    guard (1...4096).contains(input.utf8.count) else { return "profile" }
    text = input
    if subscription {
      guard let url = URLComponents(string: input), url.scheme == "https", let host = url.host,
        !host.isEmpty, url.user == nil, url.password == nil, url.fragment == nil
      else { return "subscription" }
      let check = NSAlert()
      check.messageText = "Обратиться к \(host)\(url.port.map { ":\($0)" } ?? "")?"
      check.informativeText =
        "Будет отправлен один запрос по твоей ссылке без HWID и без переходов на другие адреса. Сервис увидит IP этого Mac и может засчитать устройство или занять слот подписки. Продолжай, только если согласен."
      let update = NSButton(
        checkboxWithTitle: "Обновить профили с совпадающими названиями", target: nil, action: nil)
      update.sizeToFit()
      check.accessoryView = update
      check.addButton(withTitle: "Отмена")
      check.addButton(withTitle: "Загрузить")
      guard check.runModal() == .alertSecondButtonReturn else { return "cancelled" }
      action = "subscription"
      refresh = update.state == .on
      expectedHost = host
    }
    return nil
  }
}

struct ServicePlan: Decodable {
  struct Catalog: Decodable {
    let date, checksum: String
    let suffix, exact: Int
  }
  let database: Catalog?
  let pinned: String?
  let assignments: Int?
  let token, action, selected, component, recoveryScope: String
  let names: [String]
  let skipped, duplicates, updated, count, protected, space: Int
  let download, enabled: Bool

  @MainActor
  func approve(_ op: ServiceCommand, _ target: RouterTarget, preserveSource: Bool) -> Bool {
    guard op.action == action, action != "status" else { return false }
    if action == "checkGuard" {
      guard let mac = op.mac, enabled, !download else { return false }
      let check = NSAlert()
      check.alertStyle = .warning
      check.messageText = "Проверить защиту для одного устройства?"
      check.informativeText = """
        \(target.display)
        Устройство · \(mac)

        На 12 секунд интернет для этого устройства прервётся, в том числе для российских сервисов. Связь с домашней сетью сохранится. Не запускай проверку во время звонка или загрузки.

        После подтверждения попробуй открыть сайт на выбранном устройстве. Проверим счётчики пакетов без записи адресов сайтов. Временное правило истечёт на роутере даже при обрыве связи с Mac.
        """
      check.addButton(withTitle: "Отмена")
      check.addButton(withTitle: "Проверить защиту")
      return check.runModal() == .alertSecondButtonReturn
    }
    let titles = [
      "updateRU": "Применить расширенный список RU?", "builtinRU": "Вернуть встроенный список RU?",
      "import": "Настроить службу?", "start": "Запустить службу?", "stop": "Выключить службу?",
      "repair": "Восстановить программу службы?", "restart": "Перезапустить службу?",
      "pin": "Изменить сервер строгого режима?",
      "device": "Изменить режим устройства?",
      "select": "Сменить общий сервер?", "forget": "Убрать профиль из списка?",
      "routes": "Применить правила маршрутизации?", "restore": "Вернуть предыдущие настройки службы?",
      "remove": "Удалить службу с роутера?", "recover": "Вернуть настройки службы с этого Mac?",
    ]
    guard let title = titles[action] else { return false }
    let alert = NSAlert()
    alert.messageText = title
    var lines = [target.display]
    if action == "updateRU" {
      guard let database else { return false }
      lines.append(
        "Список доменов · \(database.date). С поддоменами · \(database.suffix). Точных · \(database.exact). Проверен SHA-256 · \(database.checksum.prefix(16))…"
      )
      lines.append(
        "При включённом разделении адреса из списка могут идти напрямую, даже при сбое службы в режиме с защитой. Строгий режим не допускает обход. Состав списка не подтверждает расположение сервера."
      )
    }
    if action == "builtinRU" {
      lines.append(
        "Расширенный список будет отключён. Сохранятся встроенные домены и пользовательские правила."
      )
    }
    if action == "remove" || (action == "recover" && !download && !preserveSource) {
      lines.append(
        "Сохраним текущие профили и правила в зашифрованной автоматической копии на этом Mac. Она заменит предыдущую автоматическую копию."
      )
    }
    if action == "remove" {
      lines.append(
        "Удалятся профили, резервная копия, служба, её правила nftables и автозапуск. Назначенные устройства перейдут на прямой выход."
      )
    } else {
      if download {
        lines.append(
          "Загрузим \(component) с GitHub. Проверим архив и программу по SHA-256. Нужно \(space/1024) МиБ в overlay. Ключи будут доступны root на роутере."
        )
      }
      if action == "import" || action == "recover" {
        lines.append(
          action == "recover"
            ? "Будут восстановлены профили, правила маршрутизации и режимы устройств из выбранной копии. Проверь их перед применением."
            : "Новых · \(names.count-updated)   Обновлено · \(updated)   Повторов · \(duplicates)   Пропущено · \(skipped)"
        )
        let preview = NSTextView(frame: NSRect(x: 0, y: 0, width: 390, height: 84))
        preview.string = names.joined(separator: "\n")
        preview.font = .systemFont(ofSize: 13)
        preview.isEditable = false
        preview.isVerticallyResizable = true
        let scroll = NSScrollView(frame: preview.frame)
        scroll.documentView = preview
        scroll.hasVerticalScroller = true
        alert.accessoryView = scroll
      }
      if action == "pin" {
        guard let mac = op.mac, let index = op.index else { return false }
        if index == -1 {
          lines.append("\(mac) → общий сервер. Строгий режим сохранится.")
        } else {
          guard let pinned else { return false }
          lines.append(
            "\(mac) → \(index+1) · \(pinned). Эксперимент. При сбое интернет закроется. Смена общего сервера не изменит назначение."
          )
        }
      }
      if let assignments {
        lines.append(
          "Устройств с закреплённым сервером · \(assignments). Дополнительные подключения требуют памяти и могут занимать порты 21011–21019. Если служба включена, проверим DNS через каждое подключение."
        )
      }
      if let mac = op.mac, let mode = op.mode {
        let labels = [
          "direct": "Напрямую", "service": "Через службу", "guard": "С защитой",
          "strict": "Строгая защита",
        ]
        lines.append("\(mac) → \(labels[mode] ?? mode)")
        if mode == "direct" || mode == "service" {
          lines.append("Для этого устройства разрешается прямой выход без защиты при сбое.")
        }
      }
      if let routes = op.routes {
        lines.append(
          "Сервисов RU напрямую · \(routes.split ? "да" : "нет"). Пользовательских правил · \(routes.rules.count)."
        )
      }
      lines.append("Общий сервер · \(selected). Устройств · \(count), с защитой · \(protected).")
      lines.append(
        enabled
          ? "Маршрутизируем TCP по IPv4. DNS проверяется через выбранный сервер с обращением к 1.1.1.1 с запросом example.com. Внешние IPv6 и UDP, кроме DNS, для этих устройств закрыты."
          : "Служба будет выключена. Для устройств с защитой интернет закроется, остальные выйдут напрямую."
      )
      lines.append(
        "Служба и правила nftables запускаются на роутере. На время проверки связь может прерваться. Сохраним предыдущую конфигурацию."
      )
    }
    lines.append(
      "Настройки подтверждаются по новому SSH-соединению. Без подтверждения пробное изменение отменится через 55 секунд."
    )
    alert.informativeText = lines.joined(separator: "\n\n")
    alert.addButton(withTitle: "Отмена")
    alert.addButton(withTitle: action == "remove" ? "Удалить" : "Настроить")
    return alert.runModal() == .alertSecondButtonReturn
  }
}
