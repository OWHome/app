import { z } from 'zod'
import { clientMode, routeIntent } from '@openwrt-home/sdk'
export const serviceState = z
  .strictObject({
    installed: z.boolean(),
    repair: z.boolean(),
    enabled: z.boolean(),
    connected: z.boolean(),
    backup: z.boolean(),
    free: z.int().nonnegative(),
    names: z.array(z.string().min(1).max(256)).max(32),
    protocols: z.array(z.string().min(1).max(48)).max(32).default([]),
    selected: z.int().nonnegative(),
    pins: z
      .record(z.string().regex(/^(?:[\da-f]{2}:){5}[\da-f]{2}$/), z.int().min(0).max(31))
      .optional(),
    devices: z
      .array(
        z.strictObject({ mac: z.string().regex(/^(?:[\da-f]{2}:){5}[\da-f]{2}$/), mode: clientMode }),
      )
      .max(128),
    routes: routeIntent,
    database: z
      .strictObject({
        date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/),
        checksum: z.string().regex(/^[a-f0-9]{64}$/),
        suffix: z.int().nonnegative().max(6000),
        exact: z.int().nonnegative().max(6000),
      })
      .optional(),
    probe: z
      .strictObject({
        ipv4: z.int().nonnegative(),
        ipv6: z.int().nonnegative(),
        dns: z.int().nonnegative(),
        escapes: z.int().nonnegative(),
      })
      .optional(),
    outcome: z.enum(['reverted', 'committed']).optional(),
    reason: z.string().optional(),
  })
  .refine(
    (v) =>
      v.protocols.length === v.names.length &&
      (!v.installed
        ? !v.enabled && !v.devices.length && !v.names.length
        : v.selected < v.names.length) &&
      Object.entries(v.pins ?? {}).every(
        ([mac, index]) =>
          index < v.names.length && v.devices.some((d) => d.mac === mac && d.mode === 'strict'),
      ) &&
      new Set(Object.values(v.pins ?? {})).size <= 3 &&
      (!v.connected || v.enabled),
  )
export type ServiceState = z.infer<typeof serviceState>
export const errors: Record<string, string> = {
  pin: 'Сначала выбери «Общий сервер» для привязанных к этому профилю устройств.',
  pinLimit: 'Одновременно можно закрепить до трёх разных профилей.',
  pinPort: 'Один из дополнительных портов 21011–21019 занят. Настройки не изменены.',
  routeCatalog: 'Не удалось получить или проверить список RU. Прежняя база сохранена.',
  noConfig: 'Не удалось прочитать текущие настройки. Проверь состояние службы.',
  backupStorage:
    'Изменение отменено. Не удалось сохранить зашифрованную копию на компьютере. Проверь защищённое хранилище и свободное место.',
  probeFailed:
    'Проверка не подтверждена. Временное правило истекает через 12 секунд. Проверь состояние службы. Если на роутере остались старые правила, перезапусти службу в приложении.',
  unsupportedService:
    'Для этой версии нужен роутер ARM64 с OpenWrt 25.12.7, стандартными LAN и WAN, firewall4, сертификатами и правами root.',
  unsupportedDNS: 'Проверь DNS, доступность LAN и WAN и штатную службу dnsmasq.',
  conflict:
    'Обнаружены чужие настройки, занятые порты или изменения файлов службы. Ничего не перезаписываем.',
  firewall:
    'Проверь сторонние службы, таблицы firewall и ускорение потоков. Для защиты требуется отключённый offload.',
  pending: 'Идёт пробное применение. Дождись завершения и обнови состояние.',
  space:
    'Недостаточно места или памяти. Для установки нужно 65 МиБ в overlay, 25 МиБ в /tmp и 106 МиБ доступной ОЗУ.',
  denied: 'Нет разрешения. Проверь, что нужные расширения установлены и включены.',
  missingDevice: 'Клиент не найден в DHCP или таблице соседей. Обнови список устройств.',
  protected:
    'Защита сохранена. Чтобы снять её, измени режим каждого защищённого устройства в настройках службы.',
  policy:
    'Проверь домены, конфликты и количество правил. Можно сохранить до 128 правил и 128 назначений.',
  unchanged: 'Эти настройки уже действуют.',
  profileVersion:
    'Эта версия расширения не распознаёт один из сохранённых профилей. Установи совместимую версию в разделе «Расширения». Настройки на роутере сохранены.',
  profile:
    'Нет подходящих профилей для этого расширения. Проверь имя сервера, TLS, параметры и размер списка. Поддерживается до 32 профилей.',
  source: 'Не удалось получить или проверить официальный архив службы с GitHub.',
  upload: 'Не удалось передать и проверить пакет. Проверь связь и свободное место.',
  subscription: 'Подписка недоступна или требует другой способ авторизации. Профили сохранены.',
  uncertain:
    'Нет подтверждения результата. Подожди 55 секунд, затем проверь состояние. Не повторяй запись до проверки.',
  stale: 'Состояние изменилось. Обнови данные и сверь план.',
  offline: 'Нет связи с роутером.',
  serviceDown: 'Не удалось подтвердить DNS через службу. Роутер вернул предыдущие настройки.',
  busy: 'Дождись завершения текущего действия.',
  cancelled: '',
}
