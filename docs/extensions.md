# OWHome SDK v1

[Русский](#ru) · [English](#en) · [Пример / Example](../examples/resources) · [AI](extension-agent.md) · [TypeScript API](../packages/sdk/src/index.ts)

<a id="ru"></a>

## Русский

### Первое расширение

На стартовом экране или в «Расширениях» открой «Как создать расширение». Кнопка «Сохранить инструкцию .md» выгружает контракт SDK, пример и сборщик в одном документе. Для самостоятельной сборки сохрани `manifest.json` и `pack.mjs` в пустую папку. Пример «Ресурсы роутера» показывает нагрузку CPU, память и время работы. Порог предупреждения меняется в «Установленных».

Команды для нового издателя с Node.js 24+ без дополнительных зависимостей

```sh
node pack.mjs keygen "$HOME/owh-publisher.pem"
node pack.mjs pack "$HOME/owh-publisher.pem" resources-1.0.0.owh
```

Создавай ключ один раз. Для следующей версии оставь идентификатор и ключ, увеличь `version` в манифесте и выбери новое имя файла. Перед установкой проверь пакет из репозитория приложения командой `pnpm extension check /path/to/resources-1.0.0.owh`.

### Сборка с помощью Go

Скопируй пример, замени `publisher`, `id`, название и описание. Для сборки нужны pnpm из package.json и Go из go.mod. Пространство `home.*` зарезервировано для компонентов приложения. Публикация в npm не требуется.

```sh
pnpm extension check examples/health/manifest.json
pnpm extension pack examples/health/manifest.json "$HOME/.keys/extension.pem" health.owh
pnpm extension check health.owh
```

Используй отдельный ключ издателя Ed25519 в формате PKCS#8 PEM. Храни закрытый ключ вне проекта с доступом только владельцу. Не используй ключи приложения, Sparkle или SSH. Передай пользователю SHA-256 открытого ключа по независимому доверенному каналу. Валидная подпись сама по себе не устанавливает личность издателя.

### Возможности и ограничения

| Поле | Правило |
| --- | --- |
| `api`, `version` | API 1, стабильная версия из трёх чисел без ведущих нулей |
| `id`, `publisher` | `издатель.имя`, две части по 2–31 знаку. Строчные латинские буквы, цифры и дефис, первый знак — буква |
| `router` | Минимальная версия OpenWrt и список обязательных служб. Наличие службы не означает, что она работает |
| `dependencies` | Идентификатор и минимальная версия каждой зависимости. Без активной зависимости расширение не получает прав |
| `permissions` | Доступны только `metrics.read` для агрегатов и `storage.private` для собственных настроек |
| `contributes` | Карточки `card.memory`, `card.cpu`, `card.uptime`. Проверка `check.memory` выводит предупреждение на карточке. `settings.threshold` меняет порог от 1 до 95% |

API описывает данные. Приложение само отображает карточки и обрабатывает события `install`, `activate`, `deactivate`, `update`, `uninstall`. Сторонний код, HTML, скрипты, произвольные файлы, сетевые запросы и SSH недоступны. Дополнительные права официальных модулей проверяет нативный слой.

### Установка, обновления и удаление

В живом сеансе открой «Расширения». Выбери локальный архив или адрес вида `https://github.com/owner/repository`. В последнем стабильном GitHub Release должен быть один файл `.owh`. Запросы к GitHub выполняются по действию пользователя без авторизации. Встроенный каталог статический. Установленные пакеты работают без доступа к GitHub.

Декларативный файл `.owh` — ZIP до 384 КиБ ровно с двумя обычными файлами. `manifest.json` содержит до 32 КиБ UTF-8. `signature.ed25519` содержит 32 байта открытого ключа и 64 байта подписи над исходными байтами манифеста. Вложенные пути, символьные ссылки и повторяющиеся поля запрещены. Файлы проверяются в памяти. Сверь отпечаток ключа и подтверди права. Приложение закрепит издателя в области текущего роутера и пользователя. Замена ключа без отдельной миграции не поддерживается.

Повтори установку с большей версией. Каждое обновление требует подтверждения. Предыдущий пакет доступен во вкладке «Установленные». Отключение отзывает права. Удаление сохраняет настройки и закреплённый ключ. Установленные на роутере ограничения остаются до отдельного подтверждённого восстановления.

<a id="official"></a>

### Официальные модули

Исходники [публичных модулей](https://github.com/PerchikKirill/openwrt-home-modules) находятся в одном репозитории. Версии модулей независимы. В `plugins/catalog` находятся только описания модуля «Фильтр рекламы», SQM, Telegram и мобильной панели. Каталог не даёт прав. Хост сверяет ключ `plugins/modules.pub`, допустимую роль, зависимости, версию и совместимость с роутером.

Панель официального расширения поставляется в `panel.js` до 768 КиБ. Подпись защищает код и манифест по правилам [SigningBytes](../plugins/archive.go). QuickJS WASM ограничивает память 24 МиБ, запуск 1,5 с и вызов 500 мс. [Рендерер](../src/shared/ui/PanelRenderer.vue) принимает ограниченное дерево элементов. [Адаптер](../src/features/router-session/model/panel.ts) проверяет операции для конкретной версии и идентификатора. У панели нет доступа к ОС, ключам, произвольным запросам или SSH.

```sh
export OWH_HOME=/path/to/openwrt-home
export OWH_KEY=/path/to/publisher.pem
./build.sh "$PWD/dist/module.owh"
(cd "$OWH_HOME" && pnpm extension check /path/to/module/dist/module.owh)
```

Используй «Расширения → Выбрать архивы» или «Установленные → Обновить из файла» для прежних записей без совместимого пакета. Можно перетащить несколько архивов вместе с их зависимостями. Права подтверждаются отдельно. В режиме полного доступа телефон использует свою установку и разрешения.

В 0.3.3 используй [файлы из общего выпуска](https://github.com/PerchikKirill/openwrt-home-modules/releases/latest). В `main` кнопка «Проверить GitHub» выбирает архив по идентификатору модуля из последнего стабильного выпуска общего репозитория. Для «Фильтра рекламы» используется `home.adfilter.owh`, для остальных модулей — `<id>.owh`. При каждом выпуске прикладывай четыре актуальных подписанных файла. Для стороннего репозитория по ссылке требуется ровно один файл `.owh` в выпуске.

<a id="en"></a>

## English

### First extension

Open «Как создать расширение» on the welcome screen or in Extensions. Export the AI instructions with the SDK contract, manifest and script in one Markdown file. Alternatively, save `manifest.json` and `pack.mjs` to an empty directory. The resources example shows three metrics and a configurable memory warning. With Node.js 24+, run the following for a new publisher.

```sh
node pack.mjs keygen "$HOME/owh-publisher.pem"
node pack.mjs pack "$HOME/owh-publisher.pem" resources-1.0.0.owh
```

Keep the key and ID for future releases. Increment `version` and pick a fresh output name. From the host checkout, run `pnpm extension check /path/to/resources-1.0.0.owh`.

### Build with Go

Copy the example and change its publisher, ID, title and description. Use the pnpm version in package.json and the Go version in go.mod. The app reserves `home.*` for signed official modules. No npm publication is required.

```sh
pnpm extension check examples/health/manifest.json
pnpm extension pack examples/health/manifest.json "$HOME/.keys/extension.pem" health.owh
pnpm extension check health.owh
```

Supply a dedicated Ed25519 publisher key in PKCS#8 PEM format. Protect the private file outside this tree with owner-only permissions. Never reuse app, Sparkle or SSH keys. Share the public key's SHA-256 fingerprint through an independent trusted channel. Signature verification alone cannot identify the publisher.

### Manifest and capabilities

| Field | Contract |
| --- | --- |
| `api`, `version` | API 1 and three stable version numbers without leading zeroes |
| `id`, `publisher` | `publisher.name`, each part 2–31 lowercase ASCII letters, digits or hyphens, starting with a letter |
| `router` | Minimum OpenWrt version and required installed services. Presence does not imply health |
| `dependencies` | Each entry requires an ID and minimum version. Missing or inactive dependencies block activation |
| `permissions` | Only `metrics.read` for aggregate metrics and `storage.private` for private preferences |
| `contributes` | `card.memory`, `card.cpu`, `card.uptime` show metrics. `check.memory` adds a warning to a card. `settings.threshold` sets a threshold of 1–95% |

The host renders data and processes `install`, `activate`, `deactivate`, `update` and `uninstall` events. Third-party packages cannot execute code, supply HTML, access files, make network calls or open SSH sessions. The native host checks additional official permissions.

### Installation, upgrades and removal

Open «Расширения» while connected. Select a local archive or a public `https://github.com/owner/repository` URL with exactly one `.owh` asset in the latest stable release. GitHub requests are explicit and unauthenticated. The bundled catalog is static. Installed packages operate offline.

A declarative package is a ZIP of at most 384 KiB with two regular files. `manifest.json` contains up to 32 KiB of UTF-8. `signature.ed25519` contains a raw 32-byte public key followed by a 64-byte signature over the exact manifest bytes. Extra paths, symbolic links and duplicate members are rejected. Verification happens in memory. Compare the fingerprint and approve permissions. The publisher key is pinned for the current router and account. Key rotation requires a separate migration.

Install a higher version to update. Every change of version needs approval. «Установленные» offers the previous package for rollback. Disabling revokes permissions. Removing preserves preferences and the publisher pin. Router protection remains until an explicit restore.

### Official modules

The [public modules](https://github.com/PerchikKirill/openwrt-home-modules) share a repository and have independent versions. The built-in catalog lists only the ad filter, SQM, Telegram and the mobile panel. Further official packages are discovered from a signed archive or repository link. The host checks the pinned publisher key, allowed role, grants, dependencies and router compatibility. Only official packages may ship a signed `panel.js` up to 768 KiB. See [SigningBytes](../plugins/archive.go). QuickJS WASM limits each panel to 24 MiB, 1.5 s at startup and 500 ms per call. The host renders a filtered tree and validates typed operations.

Use «Расширения → Выбрать архивы» for installation, «Установленные → Обновить из файла» for older entries and «Обновления» for subsequent versions. You can drop multiple packages together with their dependencies. Approve each package separately. Full phone access uses a separate store and approvals. In 0.3.3 use [the release files](https://github.com/PerchikKirill/openwrt-home-modules/releases/latest). On `main`, «Проверить GitHub» selects the matching archive from the latest stable release of the shared repository. The ad filter uses `home.adfilter.owh` and the other modules use `<id>.owh`. Include all four signed packages in each release. Third-party repositories still require exactly one `.owh` per release.
