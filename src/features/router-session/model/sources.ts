import { wailsHost } from '../../../shared/lib/wails.ts'
import { createArchiveImport } from './archiveImport.ts'
import type { MeterAction } from '../../../entities/router/index.ts'
import { ref, shallowRef } from 'vue'
import {
  lifecycle,
  manifest,
  mobileIntent,
  type MobileHost,
  type MobileIntent,
  telegramIntent,
  type TelegramIntent,
  type TelegramHost,
  sqmRates,
  type SQMIntent,
  type SQMHost,
  type PluginEvent,
  type DNSHost,
  type DNSIntent,
  type ServiceHost,
  type ServiceIntent,
} from '@openwrt-home/sdk'
import {
  extensionMessage,
  extensionSchema,
  type ExtensionAction,
  type ExtensionView,
} from '../../../entities/extension/index.ts'
import { decodeLive, mergeSamples, type LiveData } from '../../../entities/router/index.ts'
import type { Snapshot } from '../../../entities/router/index.ts'

export interface Target {
  host: string
  port: number
  user: string
}
export type BackupKind = 'service' | 'dns' | 'previousService' | 'previousDNS'
export type BackupAction =
  | { action: 'status' }
  | { action: 'recover' | 'delete'; copy: BackupKind }
  | { action: 'save'; copy: 'service' | 'dns' }
export type Command =
  | { op: 'disconnect' | 'refresh' | 'last' }
  | ({ op: 'connect'; replace?: boolean } & Target)
  | ({ op: 'forget' } & Target)
  | ({ op: 'extensions' } & ExtensionAction)
  | { op: 'extensions'; action: 'file'; archive: string; id?: string }
  | { op: 'extensions'; action: 'panel'; id: string }
  | ({ op: 'dns' } & DNSIntent)
  | ({ op: 'service' } & ServiceIntent)
  | ({ op: 'mobile' } & MobileIntent)
  | ({ op: 'telegram' } & TelegramIntent)
  | ({ op: 'sqm' } & SQMIntent)
  | { op: 'meter'; action: MeterAction }
  | { op: 'diagnose'; checkService: boolean }
  | ({ op: 'backups' } & BackupAction)

export type Reply = Partial<Target> & {
  raw?: string
  error?: string
  warning?: string
  scope?: string
  extensions?: unknown
  panel?: string
  available?: unknown
  dns?: unknown
  copies?: unknown
  diagnostic?: unknown
  meterUpdated?: boolean
  mobile?: unknown
  telegram?: unknown
  sqm?: unknown
  service?: unknown
  prediction?: unknown
}
export type Bridge = (command: Command) => Promise<Reply>
type Local = { kind: 'welcome' } | { kind: 'demo' } | { kind: 'snapshot'; data: Snapshot }
export type DashboardSource =
  Exclude<Local, { kind: 'welcome' }> | { kind: 'live'; data: LiveData; scope: string }

const messages: Record<string, string> = {
  auth: 'Вход отклонён. Проверь имя пользователя и пароль. На роутере должен быть разрешён вход по паролю.',
  changed:
    'Ключ роутера изменился. Вход остановлен до отправки пароля. Проверь адрес и выясни причину смены ключа.',
  invalid: 'Проверь адрес без http://, имя пользователя, порт и пароль.',
  unsupported:
    'Не удалось получить данные OpenWrt. Проверь доступ к ubus, jsonfilter и системным показателям.',
  offline: 'Нет связи с роутером. Проверь адрес, порт SSH и подключение к домашней сети.',
  storage:
    'Не удалось сохранить или удалить пароль на этом компьютере. Проверь доступ к защищённому хранилищу.',
  unprotected: 'Вход без проверки пароля не поддерживается. Установи пароль на роутере.',
  busy: 'Идёт другое действие. Повтори попытку через несколько секунд.',
  disconnected: 'Сеанс завершён. Подключись заново.',
  helper: 'Встроенный модуль подключения не ответил.',
  cancelled: '',
}
const describe = (code: string) =>
  messages[code] ?? 'Не удалось проверить ответ роутера. Повтори подключение.'

export function nativeBridge(): Bridge | undefined {
  const host = wailsHost()
  if (host) return (command) => host.Send(JSON.stringify(command))
  const handler = (
    window as Window & { webkit?: { messageHandlers?: { router?: { postMessage: Bridge } } } }
  ).webkit?.messageHandlers?.router
  return handler ? (command) => handler.postMessage(command) : undefined
}

export function createSources(bridge?: Bridge, initiallyHidden = false) {
  const hidden = ref(initiallyHidden)
  const source = shallowRef<Local | DashboardSource>({ kind: initiallyHidden ? 'demo' : 'welcome' })
  const busy = ref(false)
  const issue = ref('')
  const warning = ref('')
  const extensions = shallowRef<ExtensionView>()
  const extensionIssue = ref('')
  const events = shallowRef<PluginEvent[]>([])
  const releases = new Map<string, ExtensionView['catalog'][number]['manifest']>()
  function register(value: unknown) {
    const checked = extensionSchema.safeParse(value)
    const old = extensions.value?.installed ?? []
    if (checked.success) {
      for (const row of checked.data.catalog) {
        const release = releases.get(row.manifest.id)
        if (release) {
          row.manifest = release
          row.checked = true
        }
      }
    }
    extensions.value = checked.success ? checked.data : undefined
    const changes = lifecycle(
      old.map((p) => ({ ...p, enabled: p.active })),
      (extensions.value?.installed ?? []).map((p) => ({ ...p, enabled: p.active })),
    )
    if (changes.length) events.value = changes
  }
  function allowed(id: string | undefined, right: string) {
    return extensions.value?.installed.some(
      (row) =>
        row.active &&
        row.enabled &&
        (!id || row.manifest.id === id) &&
        row.manifest.permissions.some((p) => p === right),
    )
  }
  async function invoke(
    command: Extract<
      Command,
      { op: 'dns' | 'service' | 'telegram' | 'mobile' | 'sqm' | 'meter' | 'diagnose' | 'backups' }
    >,
  ): Promise<Reply> {
    if (!bridge || source.value.kind !== 'live' || hidden.value || issue.value)
      return { error: 'denied' }
    if (busy.value) return { error: 'busy' }
    const ticket = revision
    busy.value = true
    try {
      const reply = await bridge(command)
      return ticket === revision ? reply : { error: 'cancelled' }
    } catch {
      return {
        error: command.op === 'diagnose' || command.action === 'status' ? 'offline' : 'uncertain',
      }
    } finally {
      if (ticket === revision) busy.value = false
    }
  }
  const backups = async (op: BackupAction): Promise<Reply> => {
    if (op.action === 'status') return invoke({ op: 'backups', action: 'status' })
    const service = op.copy === 'service' || op.copy === 'previousService'
    if (
      op.action !== 'delete' &&
      !(service ? allowed(undefined, 'service.manage') : allowed('home.adblock', 'dns.block'))
    )
      return { error: 'denied' }
    if (op.action === 'save') return invoke({ op: 'backups', action: 'save', copy: op.copy })
    return invoke({ op: 'backups', action: op.action, copy: op.copy })
  }
  const diagnose = () => invoke({ op: 'diagnose', checkService: !!allowed(undefined, 'service.manage') })
  const meter = (action: MeterAction) => invoke({ op: 'meter', action })
  const dns: DNSHost = async (intent) =>
    allowed('home.adblock', 'dns.block') ? invoke({ ...intent, op: 'dns' }) : { error: 'denied' }
  const mobile: MobileHost = async (intent) => {
    const checked = mobileIntent.safeParse(intent)
    if (!allowed('home.mobile', 'mobile.manage') || !checked.success) return { error: 'denied' }
    if (
      checked.data.action === 'install' &&
      checked.data.manage &&
      (!allowed(undefined, 'service.manage') || !allowed(undefined, 'policy.protect'))
    )
      return { error: 'denied' }
    return invoke({ ...checked.data, op: 'mobile' })
  }
  const telegram: TelegramHost = async (intent) => {
    const checked = telegramIntent.safeParse(intent)
    if (!allowed('home.telegram', 'notifications.telegram') || !checked.success)
      return { error: 'denied' }
    return invoke({ ...checked.data, op: 'telegram' })
  }
  const sqm: SQMHost = async (intent) => {
    if (!allowed('home.sqm', 'sqm.manage')) return { error: 'denied' }
    if (intent.action === 'apply' && !sqmRates.safeParse(intent).success) return { error: 'rates' }
    return invoke({ ...intent, op: 'sqm' })
  }
  const service: ServiceHost = async (intent) => {
    if (
      !allowed(undefined, 'service.manage') ||
      (['routes', 'predict', 'updateRU', 'builtinRU'].includes(intent.action) &&
        !allowed(undefined, 'policy.route')) ||
      (['checkGuard', 'pin'].includes(intent.action) && !allowed(undefined, 'policy.protect')) ||
      (intent.action === 'pin' &&
        (!Number.isInteger(intent.index) || intent.index < -1 || intent.index >= 32)) ||
      (intent.action === 'device' &&
        ['strict', 'guard'].includes(intent.mode) &&
        !allowed(undefined, 'policy.protect'))
    )
      return { error: 'denied' }
    return invoke({ ...intent, op: 'service' })
  }
  let queue = Promise.resolve()
  function panel(id: string): Promise<string> {
    const ticket = revision
    const result = queue.then(async () => {
      if (!bridge || ticket !== revision || !allowed(id, 'storage.private')) throw Error()
      for (let attempt = 0; attempt < 80; attempt++) {
        if (ticket !== revision || !allowed(id, 'storage.private')) throw Error()
        if (!busy.value) {
          const reply = await bridge({ op: 'extensions', action: 'panel', id })
          if (ticket !== revision) throw Error()
          if (reply.panel) return reply.panel
          if (reply.error !== 'busy') throw Error()
        }
        await new Promise((resolve) => setTimeout(resolve, 100))
      }
      throw Error()
    })
    queue = result.then(
      () => {},
      () => {},
    )
    return result
  }
  const { batch: archives, reset: resetArchives } = createArchiveImport(() => {
    if (!bridge || source.value.kind !== 'live' || !extensions.value || hidden.value || busy.value)
      return
    const ticket = revision
    busy.value = true
    extensionIssue.value = ''
    return {
      async install(archive, id) {
        if (ticket !== revision) return { error: 'cancelled' }
        try {
          const response = await bridge({ op: 'extensions', action: 'file', archive, id })
          if (ticket !== revision) return { error: 'cancelled' }
          if (response.error) return { error: response.error }
          const before = extensions.value?.installed ?? []
          if (!extensionSchema.safeParse(response.extensions).success) return { error: 'invalid' }
          register(response.extensions)
          const changed = extensions.value?.installed.find(
            (row) =>
              !before.some(
                (old) =>
                  old.manifest.id === row.manifest.id &&
                  old.manifest.version === row.manifest.version &&
                  !old.packageRequired,
              ),
          )
          if (!changed) return {}
          const verb = before.some((old) => old.manifest.id === changed.manifest.id)
            ? 'Обновлено'
            : 'Установлено'
          return { label: verb + ' · ' + changed.manifest.name + ' ' + changed.manifest.version }
        } catch {
          return { error: 'uncertain' }
        }
      },
      finish() {
        if (ticket === revision) busy.value = false
      },
    }
  })
  async function manage(action: ExtensionAction) {
    if (source.value.kind !== 'live' || hidden.value || busy.value || !bridge) return
    const ticket = revision
    busy.value = true
    extensionIssue.value = ''
    try {
      const response = await bridge({ ...action, op: 'extensions' })
      if (ticket !== revision) return
      if (response.error) {
        extensionIssue.value = extensionMessage(response.error)
        return
      }
      if (action.action === 'check') {
        const release = manifest.parse(response.available)
        if (release.id !== action.id || !extensions.value) throw Error()
        releases.set(release.id, release)
        register(extensions.value)
        return
      }
      register(response.extensions)
      if (!extensions.value) extensionIssue.value = extensionMessage('invalid')
    } catch {
      if (ticket === revision) extensionIssue.value = extensionMessage('invalid')
    } finally {
      if (ticket === revision) busy.value = false
    }
  }
  let saved: Local = { kind: 'welcome' }
  let revision = 0
  function reset() {
    revision++
    resetArchives()
    releases.clear()
    extensions.value = undefined
    events.value = []
    extensionIssue.value = ''
    issue.value = ''
    warning.value = ''
    if (busy.value || source.value.kind === 'live') void bridge?.({ op: 'disconnect' }).catch(() => {})
    busy.value = false
  }
  function select(value: Local) {
    if (hidden.value) return
    reset()
    source.value = value
  }
  function present(mask: boolean) {
    if (mask === hidden.value) return
    if (mask) {
      saved = source.value.kind === 'live' ? { kind: 'welcome' } : source.value
      reset()
      source.value = { kind: 'demo' }
    } else source.value = saved
    hidden.value = mask
  }
  async function request(command: Command) {
    if (hidden.value || busy.value || !bridge) return
    const ticket = revision
    busy.value = true
    try {
      const response = await bridge(command)
      if (ticket !== revision) return
      if (response.error) {
        issue.value = describe(response.error)
        return
      }
      if (command.op === 'forget') {
        issue.value = ''
        warning.value = 'Сохранённый пароль удалён.'
        return
      }
      const previous = source.value.kind === 'live' ? source.value : undefined
      const scope = response.scope ?? previous?.scope
      if (!response.raw || !scope) throw new Error()
      const now = Date.now()
      const data = decodeLive(
        response.raw,
        now,
        !previous?.data.meter.report || now - previous.data.snapshot.at > 90000,
      )
      if (command.op === 'refresh' && previous?.data.counters.id === data.counters.id)
        data.snapshot = mergeSamples(previous.data.snapshot, data.snapshot)
      register(response.extensions)
      source.value = { kind: 'live', data, scope }
      issue.value = ''
      if (command.op === 'connect') warning.value = response.warning ? describe(response.warning) : ''
    } catch {
      if (ticket === revision) issue.value = describe('incomplete')
    } finally {
      if (ticket === revision) busy.value = false
    }
  }
  async function connect(target: Target, replace = false) {
    if (source.value.kind !== 'welcome') return
    await request({ ...target, op: 'connect', replace })
  }
  const forget = (target: Target) => request({ ...target, op: 'forget' })
  async function refresh() {
    if (source.value.kind === 'live' && !issue.value) await request({ op: 'refresh' })
  }
  const resume = () => request({ op: 'refresh' })
  return {
    source,
    hidden,
    select,
    present,
    connect,
    refresh,
    resume,
    forget,
    busy,
    issue,
    warning,
    extensions,
    extensionIssue,
    events,
    archives,
    manage,
    panel,
    meter,
    sqm,
    mobile,
    telegram,
    diagnose,
    backups,
    dns,
    service,
  }
}
