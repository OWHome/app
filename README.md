# OWHome

[Скачать 0.3.11](#ru-download) · [Downloads](#en-download) · [Сборка из исходников](#ru-build) · [Расширения](https://github.com/OWHome/modules) · [Совместимость](#ru-support)

[🇷🇺 Русский](#ru) · [🇬🇧 English](#en)

<a id="ru"></a>

## Русский

**OWHome** — бета-приложение для наблюдения за домашней сетью на **OpenWrt**. Приложение подключается к роутеру по SSH и показывает устройства, скорость, трафик и состояние Wi-Fi. Для базового мониторинга расширения не нужны. [Демо](https://owhome.github.io/#overview) работает без роутера.

<a id="ru-download"></a>

### [Скачать OWHome 0.3.11](https://github.com/OWHome/app/releases/tag/v0.3.11)

[Что нового в 0.3.11](docs/releases/v0.3.11.md) · [Как проверить аппаратный учёт WAN](docs/releases/v0.3.8.md)

| Платформа | Требования | Скачать | Проверить |
| --- | --- | --- | --- |
| Mac · Apple Silicon | macOS 14+ | [DMG](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-arm64.dmg) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-arm64.dmg.sha256) · [Sparkle](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-arm64.dmg.sig) |
| Mac · Intel | macOS 14+ | [DMG](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-x86_64.dmg) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-x86_64.dmg.sha256) · [Sparkle](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-x86_64.dmg.sig) |
| Windows x64 | Windows 10 или 11, WebView2 | [EXE](https://github.com/OWHome/app/releases/download/v0.3.11/OWHome-0.3.11-windows-x64.exe) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/OWHome-0.3.11-windows-x64.exe.sha256) |
| Linux x64 | Ubuntu 24.04 | [DEB](https://github.com/OWHome/app/releases/download/v0.3.11/owhome_0.3.11_amd64.deb) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/owhome_0.3.11_amd64.deb.sha256) |

На Mac открой меню Apple → «Об этом Mac». Для чипов Apple серии M выбери Apple Silicon. Для процессора Intel нужен образ x86-64. Обе сборки подписаны локально и не проходили нотариализацию Apple.

Windows и Linux доступны как предварительные версии с ручным обновлением. У EXE для Windows нет цифровой подписи. [Установка и первый вход](#ru-start) · [Сборка из исходников](#ru-build).

### Официальные расширения

[Скачай подписанные файлы .owh](https://github.com/OWHome/modules/releases/latest) и после подключения открой **Расширения → Выбрать архивы**. Выбери один или несколько файлов без распаковки, до 384 КиБ каждый. Приложение проверяет подпись и запрашивает разрешения для каждого модуля отдельно. В **0.3.5 и более ранних версиях** устанавливай и обновляй модули из файлов. Кнопки GitHub в этих версиях используют прежние адреса.

| Модуль | Возможности |
| --- | --- |
| [Фильтр рекламы](#ru-dns) | Фильтрация рекламы через DNS и личный список блокировок |
| [SQM](#ru-sqm) | Ограничение скорости и управление задержкой под нагрузкой |
| [Telegram](#ru-telegram) | Уведомления о состоянии сети |
| [Мобильная панель](#ru-mobile) | Доступ с iPhone в домашней сети |

В начале работы и в «Расширениях» доступна [инструкция для авторов](docs/extensions.md#ru) «Как создать расширение». Можно выгрузить задание для AI-агента вместе с исходниками примера.

### Оглавление

1. [Быстрый старт](#ru-start)
2. [Что показывает дашборд](#ru-dashboard)
3. [Снимок своего роутера](#ru-snapshot)
4. [Совместимость с OpenWrt](#ru-support)
5. [Прошивка, восстановление и риски](#ru-firmware)
6. [Данные и приватность](#ru-data)
7. [Приложение для Mac и обновления](#ru-mac) · [Сборка для всех платформ](#ru-build)
8. [План MVP](#ru-mvp)
9. [Разработка](#ru-dev)
10. [Расширения и SDK](docs/extensions.md#ru)
11. [Фильтр рекламы, копия и откат](#ru-dns)
12. [SQM и задержка под нагрузкой](#ru-sqm)
13. [Уведомления Telegram](#ru-telegram)
14. [Панель для iPhone](#ru-mobile)
15. [Лицензия](#ru-license)

<a id="ru-start"></a>

### Быстрый старт

Выбери [сборку для своего компьютера](#ru-download). Во все версии уже встроен SSH-клиент.

- **macOS.** Открой DMG, перенеси OWHome в «Программы» и запусти оттуда.
- **Windows.** Запусти EXE без установки. Понадобится Microsoft Edge WebView2 Runtime.
- **Ubuntu.** Скачай DEB и его файл SHA-256 в одну папку. Выполни в ней команды ниже, затем открой OWHome из меню приложений или командой `owhome` без sudo.

```sh
sha256sum -c owhome_0.3.11_amd64.deb.sha256 && sudo apt install ./owhome_0.3.11_amd64.deb
```

**Первое подключение**

1. В домашней сети укажи адрес или имя роутера без схемы URL. Пользователь и порт меняются в «Параметрах SSH».
2. Сравни SHA-256 отпечаток ключа с независимым доверенным источником. При сомнении отмени вход. При смене ключа приложение остановит подключение.
3. Введи пароль в нативном окне. Если хочешь сохранить пароль, отметь соответствующий пункт в этом окне. Уже настроенному роутеру доступно чтение без установки служб.
4. В «Обзоре» данные обновляются каждые 15 секунд при видимом окне. При потере связи останутся время и результаты последнего чтения. Для нового сеанса нажми «Подключиться снова».

**Для демо роутер не нужен.** В приложении нажми «Попробовать демо» или «Открыть снимок». Для запуска веб-интерфейса из исходников установи Node.js 24.12+ и pnpm 11. В корне проекта запусти

```sh
pnpm install --frozen-lockfile
pnpm dev
```

Открой [панель на этом компьютере](http://127.0.0.1:5188/). Интерфейс пока на русском языке.

<a id="ru-dashboard"></a>

### Что показывает дашборд

| Возможность | Демо | Снимок OpenWrt |
| --- | --- | --- |
| Состояние WAN, время работы, CPU, ОЗУ, температура | Симуляция | В момент сбора, если есть датчик |
| Скорость WAN | 10 минут, 30 минут или час | До 15 замеров за время сбора |
| Wi-Fi | Диапазоны, устройства, соседние точки | Сводка по каждой точке доступа |
| Трафик за день и месяц, топ устройств | Симуляция | Нет данных |
| Задержки сети и DNS | Симуляция | Нет данных |

В **Обзоре** нажми на показатель, чтобы открыть подробности. На графике WAN выбери точку мышью или стрелками клавиатуры. Пауза останавливает обновление демоданных. В узком окне дополнительные разделы находятся в нижнем меню **Ещё**.

- **Устройства** — поиск по имени, IP и MAC. При подключении по SSH доступны локальные имена и фильтр присутствия. Статус «В сети» подтверждают станции Wi-Fi и активные записи соседей LAN. Одной аренды DHCP недостаточно. При смене частного MAC появляется новая запись.
- **Трафик** — график WAN, учёт за день и месяц и расходы по устройствам.
- **Диагностика** — проверка интернета и DNS. Выбери **Wi-Fi** и нажми на строку диапазона, чтобы посмотреть подробности.
- **Роутер** — нагрузка, память, температура и сведения о системе. При подключении по SSH видны архитектура, доступное место, пакеты и службы. Установленные службы могут быть выключены.
- **Расширения** и **Подключения** доступны при подключении к роутеру. Состав группы **Управление** зависит от активных расширений. Например, раздел **Фильтры** появляется после установки модуля «Фильтр рекламы».
- **Подключения** запоминают вкладку Telegram или iPhone до закрытия окна. В **Настройках** можно переключить тему, открыть снимок, отключиться от роутера и управлять резервными копиями. На телефоне оба раздела доступны через **Ещё**.

Перед демонстрацией экрана нажми **Скрыть данные**. Панель переключится на демоданные и скроет установленные модули. Импорт будет недоступен. Выход из режима требует подтверждения. Режим запоминается и действует только внутри панели.

Состояние WAN отражает состояние интерфейса. Оно не подтверждает доступ к внешним сайтам. График показывает трафик без запуска теста скорости. Сумма подключений Wi-Fi может отличаться от числа уникальных устройств.

**Диагностика подключения.** Открой «Диагностика → Интернет», нажми «Проверить связь» и подтверди запрос. Приложение измерит ответ по SSH, отправит с роутера по три ping на шлюз и 1.1.1.1 и проверит DNS по `example.com`. Фильтрация ICMP может объяснять отсутствие ответов. DNS может ответить из кэша. Замеры и замеченные сбои остаются в памяти текущего сеанса и очищаются при выходе. Диагностика не меняет режимы клиентов. В карточке Wi-Fi показываются данные [драйвера через iw](https://wireless.docs.kernel.org/en/latest/en/users/documentation/iw.html) о сигнале и скоростях соединения, а также число соседних точек по каналам из имеющегося кэша. Активное сканирование не запускается.

**Учёт трафика на роутере** доступен в разделе «Трафик» даже без расширений. Нажми «Включить учёт» и проверь интерфейс в нативном окне. Нужны права root, штатные LAN с мостом и WAN, OpenWrt 25.12.7, nftables, 512 КиБ в overlay, 2 МиБ в /tmp и 16 МиБ доступной памяти. После проверки новое подключение SSH подтверждает установку. Без подтверждения пробное изменение отменяется через 35 секунд.

- **С ускорением потоков** OWHome ищет аппаратные счётчики приёма и передачи на выделенном порту WAN через `ethtool`. График и итоги за день и месяц включают служебный трафик порта. Разбивка по устройствам недоступна. Настройки ускорения сохраняются. Если ускорение включили после установки службы, нажми «Перезапустить» для перехода на аппаратный учёт с сохранением итогов WAN.
- **Без ускорения** при установке включается учёт WAN и устройств по MAC через nftables netdev. Уже настроенный аппаратный учёт продолжает работать в прежнем режиме.

Для проверки аппаратного учёта сравни показания `ethtool -S wan` до и после скачивания файла известного размера. Подставь имя физического порта из приложения. Для MT7531 ищи `RxBytes` и `TxBytes`. Некоторые драйверы выдают стандартные счётчики через `ethtool -S wan --groups eth-mac`. Если подходящей пары нет, график помечается как приблизительный, а накопительный учёт при ускорении недоступен. OWHome не устанавливает пакеты и не выбирает общий порт для нескольких VLAN.

Сводка показывает входящие и исходящие байты WAN с момента включения, за текущие сутки и месяц по времени роутера. Топ по MAC включает обмен с самим роутером, поэтому его сумма может отличаться от WAN. Учитывается до 512 адресов. Опрос раз в 30 секунд, график за последний час в ОЗУ, итоги на флеш при установке и далее раз в 6 часов. После отключения питания возможна потеря последнего интервала. История сайтов и DNS-запросов не записывается. «Отключить учёт» после подтверждения удаляет таблицу `netdev owh_meter` при её наличии, службу `/etc/rc.d/S96openwrt-home-meter` и данные в `/etc/openwrt-home-meter`. Временные счётчики находятся в `/tmp/openwrt-home-meter`.

<a id="ru-snapshot"></a>

### Снимок своего роутера

1. Проверь [требования](#ru-support). Оставь панель запущенной.
2. Во втором терминале открой каталог проекта и укажи адрес своего роутера или SSH-псевдоним.

   ```sh
   pnpm snapshot root@openwrt.lan
   ```

3. При первом подключении сверь отпечаток ключа роутера с доверенным источником. Системный OpenSSH обрабатывает вход в терминале. Для нестандартного порта используй SSH-псевдоним.
4. Через 15 секунд терминал покажет путь к файлу в `~/OpenWrt-Home/`. Нажми **Открыть снимок** и выбери файл `.snapshot.json`.

Панель показывает время завершения сбора. Для обновления нужен новый снимок. Кнопка **Вернуться к демо** возвращает симулятор.

<a id="ru-dns"></a>

### Фильтр рекламы, копия и откат

[Фильтр рекламы](https://github.com/OWHome/modules/releases/latest/download/home.adfilter.owh) можно установить поверх прежней версии. В каталоге OWHome 0.3.3 может отображаться старое название. Для обновления выбери новый файл без удаления модуля.

1. Сначала [сохрани резервную копию OpenWrt](https://openwrt.org/docs/guide-user/troubleshooting/backup_restore). В приложении выбери **Расширения → Выбрать архивы** и открой `home.adfilter.owh`. После подтверждения прав модуль устанавливается на компьютере. На этом шаге DNS не меняется.
2. Открой **Фильтры**. Выбери небольшую базу из пакета «Фильтр рекламы» или замени её локальным текстовым файлом с одним доменом в строке. Добавь свои блокировки. Отключение автофильтра оставляет личные правила активными. Клиенты с собственным DNS могут обойти фильтрацию.
3. Нажми **Проверить план**. Перед кнопкой «Настроить» проверь адрес, число правил и запас памяти. На время перезапуска dnsmasq возможна пауза DNS и DHCP во всей сети. Приложение не заменяет конфигурацию провайдера.
4. Сначала правила применяются в оперативной памяти. После повторного входа по SSH проверяются LAN, WAN, локальный DNS и доступный до изменения шлюз. Пробные правила отменяются через 40 секунд без подтверждения. При неопределённом результате дождись этого срока и нажми **Проверить состояние**. Запись сама не повторяется.
5. Для возврата используй **Восстановить предыдущие** или **Удалить правила с роутера**. На роутере сохраняется одна предыдущая версия собственных правил. Отключение и удаление расширения на компьютере оставляют правила в силе. При необходимости снова установи модуль и отдельно отмени изменения.

В OWHome 0.3.7 и новее с модулем 1.2.0 в разделе **Базы фильтрации** можно независимо включить AdGuard Mobile Ads, AdGuard Russian и ShadowWhisperer Ads. При первой установке выбраны все три базы, при обновлении существующих правил включи нужные базы вручную. Роутер загружает их по HTTPS через curl или uclient-fetch и оставляет только доменные правила. Фильтр исключает повторы. Проверка выполняется каждые 24 часа, после ошибки повторяется через час. Для ручной проверки нажми **Обновить сейчас**. Чтобы остановить обновления, выключи **Проверять раз в сутки** и примени изменения.

В 0.3.11 подписки исключают домены доставки уведомлений Apple. Если подписки уже включены, после обновления приложения нажми **Фильтры → Базы фильтрации → Обновить сейчас** и подтверди изменения на роутере. Личные правила и локальная база сохраняются.

В зависимости от выбранных баз роутер обращается к `filters.adtidy.org` (AdGuard) и `raw.githubusercontent.com` (ShadowWhisperer). Серверы видят внешний IP-адрес и запрошенный файл. История посещений, DNS-запросы клиентов и личные правила им не передаются. [Подробнее о внешних обращениях](https://owhome.github.io/modules/adblock/#external).

Перед загрузкой и применением проверяются доступная память, /tmp и overlay. Для защиты от некорректных загрузок один источник ограничен 4 МиБ, итоговый файл — 8 МиБ. Для локальных списков доступно 512 КиБ с учётом разделителей. На роутере сохраняется предыдущий набор правил целиком. В копию на компьютере входят локальные списки и выбор баз, при восстановлении выбранные базы загружаются заново. Если старая служба VPN не поддерживает большие списки, сначала примени её настройки в обновлённом приложении.

Нужны root, постоянный overlay, стандартные LAN и WAN, один штатный dnsmasq с конфигурацией по умолчанию и средства отложенного отката. При стороннем фильтре или изменённых файлах применение блокируется.

Приложению принадлежат каталог `/etc/openwrt-home-dns` с файлами режима 0600 и скриптом 0700, ссылка `/etc/rc.d/S18openwrt-home-dns`, временное состояние в `/tmp/openwrt-home-dns` и фрагмент `90-openwrt-home.conf` в каталоге dnsmasq. Списки доменов — заданные правила. Запросы клиентов и история посещений не записываются.

<a id="ru-sqm"></a>

### SQM и задержка под нагрузкой

1. Установи SQM в «Расширениях». Открой **Роутер → Проверить SQM**. На стенде проверена OpenWrt 25.12.7 с активными LAN и WAN, без ускорения потоков и чужих очередей. Нужны root, 32 МиБ свободной ОЗУ, 3 МиБ на overlay, 6 МиБ в /tmp. При высокой загрузке процессора или перегреве применение блокируется.
2. Если нет нужных пакетов, проверь отдельный план. Роутер запросит у [OpenWrt](https://downloads.openwrt.org/releases/25.12.7/) штатные индексы base и kmods. Используется только ключ OpenWrt 25.12 с закреплённой контрольной суммой. После проверки подписей и пробного расчёта apk может добавить только `tc-tiny`, `kmod-sched-core`, `kmod-sched-cake`, `kmod-ifb`. Это отдельная системная установка. Пакеты сохраняются после отключения SQM и при потере связи. При ошибке сначала проверь состояние повторно.
3. Измерь приём и отдачу при свободном канале. Укажи немного меньшие значения в Мбит/с (5–1000) и накладные расходы для своей линии (0–128 байт на пакет). Настройки не подбираются автоматически. Проверь план. Пределы распространяются на всю сеть. [CAKE](https://man7.org/linux/man-pages/man8/tc-cake.8.html) работает на фактическом WAN и отдельном входящем интерфейсе `owhifb`. Высокие скорости могут перегрузить процессор. Сравни задержку и скорость под нагрузкой до и после.
4. После пробного включения, изменения или отключения приложение повторно заходит по SSH. Если подтверждение не пришло, через 35 секунд роутер возвращает прежний режим. «Удалить SQM» убирает свои очереди, `owhifb`, файлы в `/etc/openwrt-home-sqm` и ссылку автозапуска `/etc/hotplug.d/iface/99-openwrt-home-sqm`. Отключение расширения на компьютере оставляет очередь на роутере.

<a id="ru-telegram"></a>

### Уведомления Telegram

1. Установи Telegram в «Расширениях». Нужны ARM64, OpenWrt 25.12.7, root, procd, системные сертификаты, точное время, 48 МиБ доступной памяти и по 12 МиБ на overlay и в /tmp. Роутеру нужен прямой доступ к [Telegram Bot API](https://core.telegram.org/bots/api). Telegram увидит IP роутера и отправленные оповещения.
2. Создай отдельного бота через @BotFather. Открой **Подключения → Telegram → Проверить привязку → Привязать бота**. Скопируй одноразовую команду из системного окна и в течение пяти минут отправь её боту в личном чате. Токен вставь только в защищённое поле системного окна. После согласия приложение проверит встроенную программу, повторно подключится по SSH и передаст данные роутеру. Служба проверит webhook и до 100 ожидающих обновлений без подтверждения чужой переписки. Чужой webhook не снимается. Код не подходит для групп или пересланных сообщений.
3. Привязка ничего не отправляет. Отметь события и нажми **Сохранить события**. «Отправить тест» требует отдельного подтверждения. Служба проверяет состояние примерно каждые 30 секунд. Категории интернета и DNS разрешают ping 1.1.1.1, для DNS добавляется запрос example.com. Сбой и возврат связи требуют двух последовательных показаний. Уведомление о новом устройстве не содержит MAC и имени. Для месячного порога нужен учёт WAN. Срок подписки задаётся вручную.
4. CPU от 90% в течение пяти минут, температура от 85 °C или менее 20 МиБ доступной памяти в течение трёх минут вызывают предупреждение. Восстановление требует трёх минут при CPU до 75%, температуре до 75 °C или доступных 35 МиБ соответственно. Потом для этой категории действует пауза 30 минут. Очередь до 24 событий хранится в ОЗУ до суток. Между сообщениями проходит минимум минута. Выключение или перезапуск роутера сбросит очередь.
5. Скрытие данных и отключение расширения на компьютере оставляют оповещения активными. **Удалить службу** останавливает процесс, убирает файлы в `/etc/openwrt-home-telegram`, автозагрузку и токен. На роутере токен и номер чата хранятся в файле с правами 0600. Читать его может root. Защищай резервные копии всей системы. Отозвать токен можно в @BotFather.

<a id="ru-mobile"></a>

### Панель для iPhone

Панель работает на роутере при выключенном компьютере. Служба слушает TCP 28443 только на IPv4 домашнего моста и принимает TLS 1.3 из своей подсети. Нужны ARM64, OpenWrt 25.12.7, root, procd, точные часы, один частный адрес LAN с префиксом от /16 до /30, отдельный интерфейс WAN, 64 МиБ доступной памяти и по 16 МиБ на overlay и в /tmp. Устройства одной LAN могут открыть страницу входа. Не настраивай переадресацию или обратный прокси для панели.

1. Установи «Мобильную панель». Открой **Подключения → iPhone → Проверить панель → Установить панель**. Выбери права телефона. Для мониторинга достаточно режима просмотра.
2. Нажми **Сохранить сертификат** на том же компьютере. Передай файл `.cer` напрямую на свой iPhone. Сверь SHA-256 с отпечатком в приложении перед установкой профиля. Для установки открой загруженный профиль в настройках iPhone. [Инструкция Apple по доверию сертификату](https://support.apple.com/en-us/102390) описывает отдельный шаг для HTTPS. Доверие к корневому сертификату действует на всём устройстве. OWHome создаёт отдельный центр для этой установки, выпускает один сертификат сайта на 360 дней и не сохраняет ключ центра. Роутер получает ключ сайта. Не обходи предупреждения Safari.
3. Подключись к домашнему Wi-Fi и выбери **Показать QR и код**. На Mac отсканируй QR-код с локальным адресом. В Windows и Linux возьми адрес из системного окна. Открой адрес в Safari, добавь страницу на экран «Домой» и запусти с новой иконки. Введи 12 символов из окна OWHome. Код действует пять минут, сгорает после пяти неверных попыток или перезапуска роутера. Новый вход заменяет предыдущий сеанс. Срок доступа до 30 дней. Телефон не получает пароль root.
4. При полном доступе панель позволяет менять сетевые настройки, устанавливать расширения и восстанавливать резервные копии. Права телефона выдаются отдельно от разрешений на компьютере. Привязывай только своё устройство.
5. Если потерял телефон, нажми **Отозвать доступ** на компьютере. Это аннулирует и открытый сеанс, и код. Режим показа и отключение расширения оставляют службу и права телефона в силе. Перед сменой несовместимой сборки или адреса выбери **Удалить панель** в исходной сборке. Она уберёт автозапуск, ключ сайта, привязку и программу из `/etc/openwrt-home-mobile`. Удали профиль с корневым сертификатом на iPhone. Настройки служб, телефонные разрешения и копии остаются на роутере. Управлять доступом телефона можно в приложении на компьютере.

<a id="ru-support"></a>

### Совместимость с OpenWrt

Встроенный модуль проверен на изолированной виртуальной OpenWrt 25.12.7 (armsr/armv8, squashfs). Проверены ключ, ошибка пароля, чтение состояния и повторный опрос. Физические устройства, другие версии, радиомодули, кастомные зоны и нестандартные имена интерфейсов требуют проверки. Для входа нужен SSH с авторизацией по паролю и правами чтения системных показателей.

Для снимка нужен доступ по SSH, утилиты `ubus` и `jsonfilter`, а также показатель `MemAvailable` в `/proc/meminfo`. Сбор данных проверен на одной конфигурации OpenWrt с PPPoE и двумя диапазонами Wi-Fi. Поддержка других устройств и версий требует проверки.

| Источник | Показатели |
| --- | --- |
| `ubus`, `jsonfilter` | Модель, выпуск OpenWrt, платформа, протокол и состояние логического интерфейса wan |
| `/proc`, `/sys` | Время работы, память, средняя загрузка CPU за интервал сбора, температура при наличии датчика CPU или SoC |
| Счётчики WAN | Мбит/с в обоих направлениях по разности байтов между замерами |
| `iw`, если доступен | Канал, ширина, частота, число подключений и средний сигнал. Шум и занятость эфира доступны при поддержке драйвером |

При нестандартном имени WAN, отсутствии `iw` или датчика часть карточек останется без данных. OWHome — независимый проект, не связанный с командой OpenWrt.

<a id="ru-firmware"></a>

### Прошивка, восстановление и риски

Если OpenWrt уже установлен и сборщик работает, для использования панели обновлять прошивку не требуется. **OWHome не устанавливает и не обновляет прошивку.**

- [Таблица поддерживаемых устройств](https://toh.openwrt.org/) — найди точную модель и аппаратную ревизию роутера. На странице устройства изучи инструкции по установке и восстановлению.
- [OpenWrt Firmware Selector](https://firmware-selector.openwrt.org/) — выбери устройство и версию OpenWrt. Перед загрузкой сверь тип образа с инструкцией для твоей модели. Для первой установки и обновления могут требоваться разные файлы.
- [Архив выпусков OpenWrt](https://downloads.openwrt.org/releases/) — здесь можно найти файлы конкретного выпуска.

> [!WARNING]
> **Прошивка роутера связана с риском.** Неподходящий образ или прерывание установки могут привести к потере настроек или полностью вывести устройство из строя. Перед прошивкой сохрани резервную копию настроек и заранее выясни, как восстановить именно свою модель. Если не удаётся подтвердить совместимость образа с аппаратной ревизией, не начинай установку.
>
> Решение об установке или обновлении прошивки ты принимаешь самостоятельно и на свой риск. В пределах, допускаемых применимым законодательством, автор OWHome не несёт ответственности за повреждение оборудования, потерю данных или другие последствия перепрошивки.

<a id="ru-data"></a>

### Данные и приватность

[Сборщик](tools/collect.sh) передаётся по SSH в стандартный ввод `sh`. Он не устанавливает пакеты и не меняет конфигурацию. Снимок содержит только поля [схемы версии 1](src/entities/router/model/schema.ts). В нём нет имён клиентов, SSID, адресов и истории соединений. Модель и версия прошивки остаются в файле. Не публикуй свои снимки без проверки.

Имена, IP и MAC нужны только в живом режиме. На компьютере остаются тема, режим показа, последняя цель, доверенные отпечатки, заданные вручную имена по MAC и созданные файлы. История посещений не собирается. «Скрыть данные» завершает живой сеанс. Выход из показа требует подтверждения.

Пароль вводится в системном окне и передаётся по SSH после проверки ключа роутера. WebView его не получает. Любой, кто имеет доступ к разблокированной учётной записи, может использовать сохранённый вход. Чтобы удалить пароль для выбранного роутера, открой **Параметры SSH → Забыть пароль**.

В разделе **Настройки → Резервные копии** можно сохранить и восстановить личный список блокировок и базу фильтра DNS. Сохранённые пароли и резервные копии привязаны к адресу, порту, пользователю и проверенному ключу SSH. После смены ключа восстановить копию не получится.

- **macOS.** Зашифрованные записи хранятся в подпапках `Logins` и `Recovery` каталога `~/Library/Application Support/OpenWrt Home/`. Для сохранения нужен модуль Secure Enclave. Если он недоступен, пароль действует только в текущем сеансе.
- **Windows.** Данные хранятся в `%LOCALAPPDATA%\OWHome`, расширения — в `%APPDATA%\OpenWrt Home\Extensions`. Пароли и резервные копии защищены Windows DPAPI. Удаление EXE не стирает эти данные.
- **Linux.** Настройки и зашифрованные записи хранятся в `$XDG_CONFIG_HOME/OWHome/Data` (обычно `~/.config/OWHome/Data`). Ключ шифрования хранится в Secret Service. Для сохранения паролей и резервных копий нужна разблокированная служба, например GNOME Keyring. Без неё можно войти на один сеанс.

Чтение показателей не меняет конфигурацию. Перед самостоятельными изменениями сохрани [резервную копию OpenWrt](https://openwrt.org/docs/guide-user/troubleshooting/backup_restore).

<a id="ru-mac"></a>

### Приложение для Mac и обновления

**Релиз 0.3.3.** В меню **OpenWrt Home** можно проверить обновления вручную или отключить ежедневную проверку. По умолчанию она включена. При появлении новой стабильной версии приложение может загрузить DMG до подтверждения установки.

**Начиная с 0.3.4.** В разделе **О приложении** и в меню **OWHome** доступны ручная проверка и переключатель ежедневной проверки. По умолчанию она выключена. Приложение проверяет стабильные [выпуски на GitHub](https://github.com/OWHome/app/releases). Загрузка DMG начинается после подтверждения в [Sparkle](https://sparkle-project.org/). Обычный коммит в `main` не запускает обновление.

<a id="ru-build"></a>

### Сборка из исходников

Версии Node.js и pnpm указаны в [package.json](package.json), версия Go — в [go.mod](go.mod). В корне репозитория выполни `pnpm install --frozen-lockfile`. Готовые файлы и контрольные суммы SHA-256 появятся в `release/`.

| Платформа | Команда | Дополнительно |
| --- | --- | --- |
| Mac с Apple Silicon | `pnpm dmg` | macOS и Xcode |
| Mac с Intel | `pnpm dmg:intel` | macOS и Xcode. Приложение и RouterHost собираются под x86-64 |
| Windows x64 | `pnpm windows` | [Проверка в GitHub Actions](https://github.com/OWHome/app/actions/workflows/windows.yml) |
| Ubuntu 24.04 x64 | `pnpm linux` | Установи `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`. [Проверка в GitHub Actions](https://github.com/OWHome/app/actions/workflows/linux.yml) |

В релизе 0.3.6 сборки добавлялись поэтапно. Исходники для [Apple Silicon](https://github.com/OWHome/app/tree/v0.3.6), [Windows](https://github.com/OWHome/app/tree/d6f10b6bc276acdca635880d6461ca1d069eca06) и [Intel Mac и Linux](https://github.com/OWHome/app/tree/8005f327d17e5dd21b438e4de605657192bdf0f0) соответствуют разным коммитам.

### Публикация сборок

Скрипт загружает фиксированную версию Sparkle с проверкой SHA-256. Для отдельного тестового образа без подписи обновления используй `LOCAL_PREVIEW=1 pnpm dmg` или `LOCAL_PREVIEW=1 pnpm dmg:intel`.

Чтобы выпустить версию, обнови `version` в `package.json`, отправь коммит в `main`, затем создай на этом коммите тег `vX.Y.Z` и отправь его в `origin`. [GitHub Actions](.github/workflows/macos-release.yml) сверяет тег с версией и историей `main`, проверяет сборки для обеих архитектур Mac, Windows и Linux и публикует все четыре файла с контрольными суммами SHA-256. Оба образа DMG получают подпись Sparkle. Для подписи нужен секрет `SPARKLE_PRIVATE_KEY` окружения `macos-release`. Если подпись не проходит проверку, публикация останавливается.

Для проверки подписи и загрузки без публикации отправь тег `vX.Y.Z-check` с той же версией, что и в `package.json`. GitHub Actions создаст черновик со всеми четырьмя сборками, подписями Sparkle и контрольными суммами. После проверки удали черновик и тестовый тег.

Для проверки без публикации выбери **Actions → macOS release → Run workflow** и укажи `arm64` или `x86_64`. Образ без подписи обновления хранится в артефактах семь дней. Локальные команды сборки DMG используют ключ Sparkle из Связки ключей, если он доступен. Обновление на Mac требует образ и подпись для нужной архитектуры.

<a id="ru-mvp"></a>

### План MVP

Отметки относятся к проверкам на стенде.

- [x] Подключение из приложения, проверка ключа, чтение базовых возможностей и обновление показателей на стенде.
- [x] Предварительный просмотр изменений, резервная копия и автоматический откат при потере связи.
- [ ] Проверка на нескольких моделях и версиях OpenWrt, автоматические проверки, подписанные установщики и проверка обновления между версиями на macOS, Windows и Linux.

Привязка Telegram проверена с локальной имитацией API. Для проверки с реальным ботом потребуется отдельное согласие владельца.

<a id="ru-dev"></a>

### Разработка

Vue 3, TypeScript, Vite, Nuxt UI, Tailwind CSS. Интерфейс и утилита Node.js используют одну схему данных на Zod.

```sh
pnpm install --frozen-lockfile
pnpm check
pnpm exec turbo run build
pnpm preview
```

Монорепозиторий использует pnpm workspaces и Turborepo. В него входят приложение, SDK и пример. Слои FSD в `src/` идут от `app` к `pages`, `features`, `entities` и `shared`. Для импорта из другого слоя используй публичный `index.ts` слайса. Границы проверяет `pnpm check`. [Сборка официальных модулей](docs/extensions.md#official) выполняется в [общем репозитории](https://github.com/OWHome/modules).

<a id="ru-license"></a>

### Лицензия

Код и документация проекта доступны по [лицензии MIT](LICENSE). Сторонние компоненты распространяются на условиях своих лицензий.

Права на [название и логотип OWHome](BRANDING.md) остаются у Кирилла (PerchikKirill).

[↑ К оглавлению](#ru) · [English ↓](#en)

---

<a id="en"></a>

## English

**OWHome** is a beta app for monitoring home networks on **OpenWrt**. It connects over SSH to show devices, traffic and Wi-Fi status. Try the [interactive demo](https://owhome.github.io/#overview) without a router.

<a id="en-download"></a>

### [Download OWHome 0.3.11](https://github.com/OWHome/app/releases/tag/v0.3.11)

[What's new in 0.3.11](docs/releases/v0.3.11.md) · [How to check hardware WAN counters](docs/releases/v0.3.8.md) (both in Russian)

| Platform | Requirements | Download | Verify |
| --- | --- | --- | --- |
| Mac · Apple Silicon | macOS 14+ | [DMG](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-arm64.dmg) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-arm64.dmg.sha256) · [Sparkle](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-arm64.dmg.sig) |
| Mac · Intel | macOS 14+ | [DMG](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-x86_64.dmg) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-x86_64.dmg.sha256) · [Sparkle](https://github.com/OWHome/app/releases/download/v0.3.11/OpenWrt-Home-0.3.11-x86_64.dmg.sig) |
| Windows x64 | Windows 10 or 11, WebView2 | [EXE](https://github.com/OWHome/app/releases/download/v0.3.11/OWHome-0.3.11-windows-x64.exe) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/OWHome-0.3.11-windows-x64.exe.sha256) |
| Linux x64 | Ubuntu 24.04 | [DEB](https://github.com/OWHome/app/releases/download/v0.3.11/owhome_0.3.11_amd64.deb) | [SHA-256](https://github.com/OWHome/app/releases/download/v0.3.11/owhome_0.3.11_amd64.deb.sha256) |

On a Mac, open the Apple menu → About This Mac. For an Apple M-series chip, choose Apple Silicon. For an Intel processor, choose the x86-64 image. Both Mac builds are ad hoc signed and have not been notarized by Apple.

Windows and Linux are preview builds with manual updates. The Windows EXE is unsigned. [Installation and first connection](#en-start) · [Build from source](#en-build).

Monitoring works without extensions. [Download signed modules](https://github.com/OWHome/modules/releases/latest) for DNS filtering, SQM, Telegram alerts and the mobile panel. In **0.3.5 and earlier**, install and update packages from files. The GitHub buttons in those versions use the previous repository paths.

**Extensions.** After connecting, open **Расширения → Выбрать архивы** and select one or more signed `.owh` files up to 384 KiB each. You can also drop the files into Extensions. The app verifies the signature, requests permissions and shows the result for each package separately. Use «Установленные → Обновить из файла» for legacy installations. Router services keep running. Open «Как создать расширение» on the welcome screen or in Extensions to export the example and instructions for an AI agent. See the [author guide](docs/extensions.md#en).

### Contents

1. [Quick start](#en-start)
2. [Dashboard features](#en-dashboard)
3. [Collect a router snapshot](#en-snapshot)
4. [OpenWrt compatibility](#en-support)
5. [Firmware, recovery and risks](#en-firmware)
6. [Data and privacy](#en-data)
7. [Mac app and updates](#en-mac) · [Build for all platforms](#en-build)
8. [MVP roadmap](#en-mvp)
9. [Development](#en-dev)
10. [Extensions and SDK](docs/extensions.md#en)
11. [Ad filtering, backup and rollback](#en-dns)
12. [SQM and latency under load](#en-sqm)
13. [Telegram notifications](#en-telegram)
14. [iPhone panel](#en-mobile)
15. [License](#en-license)

<a id="en-start"></a>

### Quick start

Choose the [build for your computer](#en-download). All builds include an SSH client.

- **macOS.** Open the DMG, drag OWHome to Applications and start it there.
- **Windows.** Run the portable EXE directly. Microsoft Edge WebView2 Runtime is required.
- **Ubuntu.** Save the DEB and its SHA-256 file in the same folder and run the commands below from that folder. Launch OWHome from the desktop menu or run `owhome` as your regular user.

```sh
sha256sum -c owhome_0.3.11_amd64.deb.sha256 && sudo apt install ./owhome_0.3.11_amd64.deb
```

**First connection**

1. Enter the router address or hostname on your LAN. Expand «Параметры SSH» for port and username.
2. Verify the SHA-256 fingerprint using an independent trusted source. Cancel if uncertain. A changed key stops login.
3. Enter the password in the native window. Saving it is optional. Reading status installs no services.
4. The visible dashboard refreshes every 15 seconds. After a disconnect, it shows the last reading and timestamp. Select «Подключиться снова» to reconnect.

**The demo works without a router.** Choose «Попробовать демо» or «Открыть снимок» in the app. To run the web UI from source, install Node.js 24.12+ and pnpm 11. Run these commands from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm dev
```

Open [the dashboard on this computer](http://127.0.0.1:5188/). The interface is currently in Russian.

<a id="en-dashboard"></a>

### Dashboard features

| Feature | Demo | OpenWrt snapshot |
| --- | --- | --- |
| WAN status, uptime, CPU, RAM, temperature | Simulated | Values at collection time, subject to sensor availability |
| WAN speed | 10 minutes, 30 minutes or one hour | Up to 15 samples during collection |
| Wi-Fi | Bands, devices, nearby access points | Aggregate data for each access point |
| Daily and monthly traffic, top devices | Simulated | Unavailable |
| Network and DNS latency | Simulated | Unavailable |

In **Обзор** (Overview), select a metric to open its details. Use the mouse or arrow keys to inspect a point on the WAN chart. Pause freezes the simulation. On narrow screens, open **Ещё** (More) in the bottom bar for additional sections.

- **Устройства** (Devices) supports search by name, IP or MAC address. A live connection adds local names and presence filters. Wi-Fi associations or reachable LAN neighbours confirm presence. A DHCP lease alone is insufficient. A new private MAC is treated as a separate device.
- **Трафик** (Traffic) shows the WAN chart, daily and monthly totals and per-device usage.
- **Диагностика** (Diagnostics) groups internet and DNS checks. Select **Wi-Fi** and click a band to expand it.
- **Роутер** (Router) shows CPU load, memory, temperature and system details. Live mode adds architecture, storage, packages and detected services. Installed services may be inactive.
- **Расширения** (Extensions) and **Подключения** (Connections) appear when connected. Active extensions determine which sections appear under **Управление** (Management). For example, The ad filter adds **Фильтры** (Filters).
- **Connections** remembers the selected Telegram or iPhone tab until you close the window. Use **Настройки** (Settings) to change the theme, open a snapshot, disconnect or manage backups. On a phone, find both sections under **Ещё** (More).

Before sharing your screen, click **Скрыть данные** (Hide data). The app switches to demo data, hides installed extensions, disables imports and asks for confirmation before revealing data again. The setting persists and covers only this app.

WAN status reports the interface state. It cannot confirm that external sites are reachable. The chart measures traffic without running a speed test. Wi-Fi connection counts may differ from unique device counts.

**Connection diagnostics.** In Diagnostics → Internet, choose «Проверить связь» and confirm. The app measures SSH latency. The router sends three pings each to the gateway and 1.1.1.1, then resolves `example.com`. ICMP filtering can prevent replies and DNS can use cached answers. Samples and observed outages stay in session memory and clear on disconnect. The diagnostic does not change device modes. Wi-Fi cards include signal and client link rates [reported by iw](https://wireless.docs.kernel.org/en/latest/en/users/documentation/iw.html), plus neighbouring AP counts by channel from existing cached results. No active scan is started.

**Traffic accounting** is an optional core feature. In Traffic, choose «Включить учёт» and verify the interface in the native dialog. It requires root, standard bridged LAN and WAN interfaces, OpenWrt 25.12.7, nftables, 512 KiB free overlay, 2 MiB free /tmp and 16 MiB available RAM. A second SSH connection confirms the trial. Unconfirmed changes expire after 35 seconds.

- **With flow offload**, OWHome looks for a pair of hardware byte counters on the dedicated WAN port via `ethtool`. The chart and daily and monthly totals include port overhead. Per-device usage is unavailable. OWHome leaves acceleration unchanged. If you enabled offload after installing the meter, select «Перезапустить» to switch to port accounting and keep existing WAN totals.
- **Without offload**, new installations use interface counters and per-device nftables netdev accounting. An existing hardware meter keeps using port counters.

Compare `ethtool -S wan` before and after downloading a file of known size. Use the physical port name shown in the app. Look for `RxBytes` and `TxBytes` on MT7531. Some drivers provide standard counters through `ethtool -S wan --groups eth-mac`. If no supported pair is available with acceleration enabled, the live chart is marked approximate and totals are unavailable. OWHome does not install packages or guess the parent port of a VLAN.

WAN totals cover the current day and month since enrollment, using the router clock. Per-device rankings include traffic with the router, so they can differ from WAN. At most 512 MAC addresses are counted. The service samples every 30 seconds, retains one hour of speed samples in RAM and checkpoints totals to flash on install and every six hours. A power cut can lose the last interval. No site or DNS history is collected. Confirming «Отключить учёт» removes the `netdev owh_meter` table if used, `/etc/rc.d/S96openwrt-home-meter` startup link and data in `/etc/openwrt-home-meter`. Temporary counters live in `/tmp/openwrt-home-meter`.

<a id="en-snapshot"></a>

### Collect a router snapshot

1. Check the [requirements](#en-support). Keep the dashboard running.
2. In a second terminal, open the repository directory. Replace the example with your router address or SSH alias.

   ```sh
   pnpm snapshot root@openwrt.lan
   ```

3. On the first connection, verify the host key fingerprint against a trusted source. System OpenSSH handles authentication in the terminal. Use an SSH alias for a custom port.
4. After about 15 seconds, the terminal prints a file path under `~/OpenWrt-Home/`. Click **Открыть снимок** (Open snapshot) and select the `.snapshot.json` file.

The dashboard displays the time collection finished. Collect a new snapshot to refresh the figures. **Вернуться к демо** returns to the simulator.

<a id="en-dns"></a>

### Ad filtering, backup and rollback

[Фильтр рекламы](https://github.com/OWHome/modules/releases/latest/download/home.adfilter.owh) can be installed over the previous version. The 0.3.3 catalog may show the former name. Select the new file without removing the installed module.

1. [Back up OpenWrt](https://openwrt.org/docs/guide-user/troubleshooting/backup_restore) first. Choose **Расширения → Выбрать архивы** and select `home.adfilter.owh`. Approving permissions installs the extension on your computer without changing DNS on the router.
2. Open **Фильтры**. Choose the list from the ad filter package or import a local text file with one domain per line. Personal rules remain active when the automatic filter is off. Clients using another DNS resolver may bypass the filter.
3. Select **Проверить план**. Check the target, rule count and free space before confirming. Restarting dnsmasq can briefly interrupt DNS and DHCP across the LAN. ISP configuration is preserved.
4. The trial runs in RAM. A second SSH session checks LAN, WAN, local DNS and the gateway if it responded before the change. Unconfirmed trials revert after 40 seconds. On an uncertain result, wait for that interval and use **Проверить состояние**. No write retries occur automatically.
5. Choose **Восстановить предыдущие** to restore the previous owned generation or **Удалить правила с роутера** to remove the filter entirely. Disabling or uninstalling the desktop extension leaves router settings intact. Reinstall it if needed to revert those settings.

With OWHome 0.3.7 or later and filter 1.2.0, **Базы фильтрации** offers separate AdGuard Mobile Ads, AdGuard Russian and ShadowWhisperer Ads switches. New installs select all three. Existing installations opt in. The router fetches HTTPS lists with curl or uclient-fetch, extracts DNS rules and removes duplicates. Checks run every 24 hours with an hourly retry after failures. Select **Обновить сейчас** for a manual refresh or disable **Проверять раз в сутки** and apply to stop the schedule.

Version 0.3.11 excludes Apple Push delivery domains from subscriptions. If subscriptions are already active, update the app, select **Фильтры → Базы фильтрации → Обновить сейчас** (Filters → Filter lists → Update now) and confirm the router changes. Personal rules and the local list are preserved.

Depending on your selection, the router contacts `filters.adtidy.org` (AdGuard) and `raw.githubusercontent.com` (ShadowWhisperer). The servers see the public IP address and requested file. Downloads do not send browsing history, client DNS queries or personal rules.

RAM, tmpfs and overlay checks run before download and activation. Safety ceilings are 4 MiB per download, 8 MiB per generation and 512 KiB for local lists including separators. Router rollback preserves the full previous generation. Computer backups store local lists and source preferences and fetch the selected sources on recovery. Reapply settings on older VPN installations with the updated host before using large lists.

Requires root, a persistent overlay, default LAN and WAN interfaces, one stock dnsmasq with its default configuration and the rollback utilities. Existing third-party DNS filters or modified files can prevent installation.

Owned paths are `/etc/openwrt-home-dns` (data mode 0600, boot script 0700), the `/etc/rc.d/S18openwrt-home-dns` symlink, temporary state in `/tmp/openwrt-home-dns` and the `90-openwrt-home.conf` fragment in the runtime dnsmasq directory. Domain lists contain configured rules only. The app does not log DNS queries or browsing history.

<a id="en-sqm"></a>

### SQM and latency under load

1. Install SQM in Extensions and choose **Router → Проверить SQM**. The tested guest runs OpenWrt 25.12.7 with active LAN and WAN, no flow offloading or existing shaper. It requires root, 32 MiB available RAM, 3 MiB on the overlay and 6 MiB in /tmp. High CPU usage or temperature blocks changes.
2. If components are missing, review the separate installation plan. The router uses only the official [OpenWrt](https://downloads.openwrt.org/releases/25.12.7/) base and kmods feeds with the pinned OpenWrt 25.12 signing key. After signature checks and simulation, apk may add only `tc-tiny`, `kmod-sched-core`, `kmod-sched-cake` and `kmod-ifb`. This is a separate system change. Packages remain installed on disconnect and after removing SQM. Check status again if an error occurs.
3. Measure both directions on an idle link. Enter slightly lower download and upload rates (5–1000 Mbit/s) and the correct overhead for the line (0–128 bytes per packet). Review the plan. [CAKE](https://man7.org/linux/man-pages/man8/tc-cake.8.html) applies to the whole network, using the current WAN interface and a separate ingress device, `owhifb`. High rates may overwhelm the CPU. Compare latency and throughput under load before and after the change.
4. Enabling, changing or removing the queues requires a second SSH connection. Without confirmation, the previous mode returns after 35 seconds. «Удалить SQM» removes the owned queues, `owhifb`, settings under `/etc/openwrt-home-sqm` and the hook `/etc/hotplug.d/iface/99-openwrt-home-sqm`. Disabling the desktop extension leaves router settings in place.

<a id="en-telegram"></a>

### Telegram notifications

1. Install Telegram in Extensions. Requirements are ARM64, OpenWrt 25.12.7, root, procd, trusted system certificates, a correct clock, 48 MiB available RAM and 12 MiB each on the overlay and in /tmp. The router connects directly to the [Telegram Bot API](https://core.telegram.org/bots/api). Telegram receives the router’s public IP and notifications.
2. Create a dedicated bot via @BotFather. In Connections → Telegram choose «Проверить привязку» and «Привязать бота». Copy the one-time command from the native dialog and send it to the bot privately within five minutes. Enter the token only in the secure field of the native dialog. After confirmation the app verifies the packaged worker and opens a second SSH connection before transferring credentials. The router checks for webhooks and inspects up to 100 pending updates without acknowledging other messages. It leaves existing webhooks alone and rejects groups and forwarded messages.
3. Pairing sends no notifications. Choose topics and save them. Sending a test message requires its own confirmation. Checks run about every 30 seconds. Internet and DNS topics enable pings to 1.1.1.1. DNS also resolves example.com. Network changes need two consecutive readings. A new-device notification omits names and MACs. Monthly alerts require the WAN meter. Set the subscription expiry manually.
4. Alerts require CPU at or above 90% for five minutes, temperature at or above 85 °C or available memory below 20 MiB for three minutes. Recovery requires three minutes at or below 75% CPU, at or below 75 °C or at least 35 MiB available, respectively. A 30-minute quiet period follows. Up to 24 events wait in RAM for up to a day. Messages are at least one minute apart. A reboot clears the queue.
5. Privacy mode and disabling the desktop extension leave notifications running. «Удалить службу» stops the service and removes its startup entries, token and files in `/etc/openwrt-home-telegram`. The worker needs a root-readable token and private chat ID on the router, mode 0600. Protect full system backups. Revoke the token via @BotFather.

<a id="en-mobile"></a>

### iPhone panel

The router serves the panel when the computer is off. TCP 28443 binds to the LAN bridge and its IPv4 address. The service accepts TLS 1.3 from the same subnet. It requires ARM64, OpenWrt 25.12.7, root, procd, accurate clocks, one private LAN address with a /16 to /30 prefix, a separate WAN interface, 64 MiB available RAM and 16 MiB each on the overlay and in /tmp. Other LAN clients can open the sign-in page. Do not expose it through port forwarding or a reverse proxy.

1. Install «Мобильная панель» from Extensions. In Connections → iPhone choose **Проверить панель → Установить панель**. Choose the access level. Read-only access is sufficient for monitoring.
2. Choose **Сохранить сертификат** on the computer that installed the service. Send the `.cer` directly to your iPhone. Compare its SHA-256 fingerprint with the fingerprint displayed in OWHome before installing the profile in iPhone settings. Enable HTTPS trust separately as described by [Apple](https://support.apple.com/en-us/102390). Trusting a root affects the entire device. OWHome generates a dedicated root, issues one 360-day site certificate and discards the root signing key. The router receives the site key. Never bypass Safari trust warnings.
3. Connect to home Wi-Fi and choose **Показать QR и код**. On a Mac, scan the QR code containing the local address. On Windows and Linux, use the address in the native dialog. Open it in Safari, add it to the Home Screen, then launch it from its new icon and enter the 12-character code shown by OWHome. Codes expire in five minutes, after five failed attempts or on router reboot. A new pairing replaces the previous session. Access lasts up to 30 days. The phone receives no SSH password.
4. Full access allows changing network settings, managing extensions and restoring backups. Phone permissions are independent of desktop permissions. Pair only your own device.
5. Use **Отозвать доступ** on your computer to invalidate both the code and the session. Privacy mode and disabling the extension preserve access. Before changing the address or switching to an incompatible build, choose **Удалить панель** in the original build to remove startup entries, pairing, site key and program in `/etc/openwrt-home-mobile`. Remove the root profile on the phone as well. Service settings, phone extension grants and encrypted copies remain on the router. Manage phone access from the desktop app.

<a id="en-support"></a>

### OpenWrt compatibility

The bundled SSH client has been tested on an isolated virtual OpenWrt 25.12.7 (armsr/armv8, squashfs) for host verification, authentication failure, collection and refresh. Hardware, radios, other builds and nonstandard interfaces need validation. Live mode requires SSH password authentication and read access to system metrics.

Snapshot collection requires SSH access, `ubus`, `jsonfilter` and the `MemAvailable` field in `/proc/meminfo`. Collection has been verified on one dual-band OpenWrt setup using PPPoE. More devices and firmware versions need testing.

| Source | Metrics |
| --- | --- |
| `ubus`, `jsonfilter` | Model, OpenWrt release, target platform, protocol and state of the logical wan interface |
| `/proc`, `/sys` | Uptime, memory, average CPU usage over the sampling interval and temperature from a supported CPU or SoC sensor |
| WAN counters | Download and upload rates in Mbps calculated from byte deltas |
| `iw`, when available | Channel, width, frequency, number of connections and average signal. Noise and airtime usage depend on driver support |

Custom WAN names, missing `iw` or unavailable sensors can leave some readings blank. OWHome is an independent project with no affiliation to the OpenWrt team.

<a id="en-firmware"></a>

### Firmware, recovery and risks

If your device already runs OpenWrt and the collector works, no firmware change is required. **OWHome does not install or upgrade firmware.**

- [Table of Hardware](https://toh.openwrt.org/) — find the exact model and hardware revision. Read the device-specific installation and recovery instructions.
- [OpenWrt Firmware Selector](https://firmware-selector.openwrt.org/) — select your device and release. Verify the image type against the device guide. Initial installations and upgrades may require different files.
- [OpenWrt release archive](https://downloads.openwrt.org/releases/) — files for specific releases.

> [!WARNING]
> **Flashing firmware carries risks.** An incompatible image or interrupted installation can erase settings or permanently disable your router. Back up your configuration and identify a recovery method for your exact model first. Do not proceed if you cannot confirm compatibility with your hardware revision.
>
> You decide whether to install or upgrade firmware at your own risk. To the extent permitted by applicable law, the author of OWHome accepts no responsibility for hardware damage, data loss or other consequences of flashing firmware.

<a id="en-data"></a>

### Data and privacy

OpenSSH sends the [collector](tools/collect.sh) to the standard input of `sh`. It installs no packages and makes no configuration changes. Snapshots contain only fields in the [version 1 schema](src/entities/router/model/schema.ts). They exclude client names, SSIDs, addresses and connection history. The model and firmware version remain visible. Review snapshots before sharing.

Live mode uses client names, IPs and MAC addresses. The theme, presentation mode, last destination, pinned fingerprints, user-defined names by MAC and saved files stay on your computer. No browsing history is collected. Hiding data ends the live session. Revealing data requires confirmation.

Enter the password in the native dialog. The app sends it over SSH after verifying the host key. The WebView never receives it. Anyone using your unlocked account can reuse a saved login. Select the destination and choose **Параметры SSH → Забыть пароль** to remove it.

Use **Settings → Backups** to save or restore personal DNS rules and the filter list. Saved credentials and backups are bound to the host, port, user and verified SSH key. Changing the host key prevents restoring an existing backup.

- **macOS.** Encrypted records are stored under `~/Library/Application Support/OpenWrt Home/` in the `Logins` and `Recovery` folders. Saving them requires the Secure Enclave. If unavailable, the password is used only for the current session.
- **Windows.** App data lives in `%LOCALAPPDATA%\OWHome` and extensions in `%APPDATA%\OpenWrt Home\Extensions`. Windows DPAPI protects saved credentials and backups. Removing the EXE leaves these files in place.
- **Linux.** Settings and encrypted records live in `$XDG_CONFIG_HOME/OWHome/Data` (normally `~/.config/OWHome/Data`). An unlocked Secret Service provider such as GNOME Keyring holds the encryption key. Session-only SSH access works without it.

Reading metrics does not change the configuration. [Back up OpenWrt](https://openwrt.org/docs/guide-user/troubleshooting/backup_restore) before making manual changes.

<a id="en-mac"></a>

### Mac app and updates

**Release 0.3.3.** Use the **OpenWrt Home** menu to check manually or disable daily checks. By default, daily checks are enabled and may download a DMG before you confirm installation.

**Starting with 0.3.4.** Use **О приложении** (About) or the **OWHome** menu to check manually or enable daily checks. Daily checks are off by default. OWHome checks stable [GitHub Releases](https://github.com/OWHome/app/releases) and downloads the DMG only after you confirm installation in [Sparkle](https://sparkle-project.org/). A push to `main` does not trigger an update.

<a id="en-build"></a>

### Build from source

Use the Node.js and pnpm versions in [package.json](package.json) and the Go version in [go.mod](go.mod). Run `pnpm install --frozen-lockfile` from the repository root. Packages and SHA-256 checksums are written to `release/`.

| Platform | Command | Requirements and checks |
| --- | --- | --- |
| Apple Silicon Mac | `pnpm dmg` | macOS and Xcode |
| Intel Mac | `pnpm dmg:intel` | macOS and Xcode. The app and RouterHost both target x86-64 |
| Windows x64 | `pnpm windows` | [GitHub Actions](https://github.com/OWHome/app/actions/workflows/windows.yml) |
| Ubuntu 24.04 x64 | `pnpm linux` | Install `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`. [GitHub Actions](https://github.com/OWHome/app/actions/workflows/linux.yml) |

The 0.3.6 builds were added in stages. See the source revisions for [Apple Silicon](https://github.com/OWHome/app/tree/v0.3.6), [Windows](https://github.com/OWHome/app/tree/d6f10b6bc276acdca635880d6461ca1d069eca06) and [Intel Mac and Linux](https://github.com/OWHome/app/tree/8005f327d17e5dd21b438e4de605657192bdf0f0).

### Publishing builds

The build script downloads a pinned Sparkle release and verifies its SHA-256 digest. Use `LOCAL_PREVIEW=1 pnpm dmg` or `LOCAL_PREVIEW=1 pnpm dmg:intel` for a separate preview image without an update signature.

To release, update `version` in `package.json`, push the commit to `main`, then tag that commit `vX.Y.Z` and push the tag to `origin`. [GitHub Actions](.github/workflows/macos-release.yml) checks the version and ancestry on `main`, verifies the builds for both Mac architectures, Windows and Linux, and publishes all four packages with SHA-256 checksums. Both DMGs include Sparkle update signatures. Signing requires the `SPARKLE_PRIVATE_KEY` secret in the `macos-release` environment. A failed signature check stops publication.

To test signing and uploads without publishing, push a `vX.Y.Z-check` tag matching the version in `package.json`. GitHub Actions creates a draft with all four packages, Sparkle signatures and checksums. Remove the draft and test tag after verification.

To build without publishing, choose **Actions → macOS release → Run workflow** and select `arm64` or `x86_64`. The image is kept for seven days without an update signature. Local DMG builds use the Sparkle key from Keychain when available. Mac updates require an image and signature for the correct architecture.

<a id="en-mvp"></a>

### MVP roadmap

Checked items refer to the virtual test bench.

- [x] Connect from the app, verify the host key, detect basic capabilities and refresh readings on a virtual router.
- [x] Preview changes, back up configuration and automatically roll back on loss of connectivity.
- [ ] Verify several router models and OpenWrt versions, automate checks, sign installers and test upgrades on macOS, Windows and Linux.

Telegram pairing has been tested with a local API fixture. Testing with a real bot requires separate consent from the owner.

<a id="en-dev"></a>

### Development

Vue 3, TypeScript, Vite, Nuxt UI and Tailwind CSS. The dashboard and Node.js collector share a Zod schema.

```sh
pnpm install --frozen-lockfile
pnpm check
pnpm exec turbo run build
pnpm preview
```

The pnpm workspace uses Turborepo for the host, SDK and example. The FSD layers in `src/` are `app`, `pages`, `features`, `entities` and `shared`. Import lower slices via their public `index.ts`. Run `pnpm check` to verify boundaries. [Official panels](docs/extensions.md#en) share [one repository](https://github.com/OWHome/modules).

<a id="en-license"></a>

### License

The project’s code and documentation are available under the [MIT License](LICENSE). Third-party components retain their own licenses.

Kirill (PerchikKirill) reserves all rights to the [OWHome name and logo](BRANDING.md).

[↑ Contents](#en) · [Русский ↑](#ru)
