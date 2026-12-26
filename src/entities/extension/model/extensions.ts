import { z } from 'zod'
import { detached, manifest, registrations, type Slot } from '@openwrt-home/sdk'
const item = z
  .strictObject({
    manifest: z.union([manifest, detached]),
    enabled: z.boolean(),
    active: z.boolean(),
    reason: z.string().optional(),
    previous: z.string().optional(),
    repository: z.string().optional(),
    packageRequired: z.boolean().optional(),
    checked: z.boolean().optional(),
    threshold: z.int().min(1).max(95).optional(),
  })
  .refine(
    (row) =>
      row.manifest.contributes.length > 0 ||
      (!row.active && row.packageRequired === true && row.reason === 'packageRequired'),
  )
export const extensionSchema = z.strictObject({
  catalog: z.array(item).max(64),
  installed: z.array(item).max(64),
})
export type ExtensionView = z.infer<typeof extensionSchema>
export type ExtensionItem = z.infer<typeof item>
export type ExtensionAction =
  | { action: 'install' | 'check' | 'enable' | 'disable' | 'remove' | 'rollback'; id: string }
  | { action: 'github'; repository: string; id?: string }
  | { action: 'threshold'; id: string; threshold: number }
export function contributions(view?: ExtensionView) {
  const rows = view?.installed.filter((i) => i.active) ?? []
  const slots = registrations(rows)
  return {
    provider: (slot: Slot) => {
      const match = slots.find((s) => s.slot === slot)
      return match && rows.find((row) => row.manifest.id === match.id)?.manifest
    },
    has: (slot: Slot) => slots.some((s) => s.slot === slot),
    cards: slots
      .filter((s) => s.slot.startsWith('card.'))
      .map((s) => ({ ...s, plugin: rows.find((p) => p.manifest.id === s.id)! })),
  }
}
const reasons: Record<string, string> = {
  packageRequired: 'Установи отдельный подписанный пакет. Прежние настройки сохранены.',
  denied: 'Действие не разрешено. Проверь права расширения.',
  storage: 'Состояние расширений недоступно. Проверь права на каталог приложения.',
  busy: 'Идёт другое действие. Повтори попытку через несколько секунд.',
  disconnected: 'Сеанс завершён. Подключись заново.',
  offline: 'Нет связи с роутером. Проверь подключение.',
  uncertain: 'Проверь список установленных расширений перед повторной попыткой.',
  archive: 'Архив повреждён, не прошёл проверку подписи или содержит недопустимые файлы.',
  source:
    'Выпуск недоступен. Проверь публичный репозиторий GitHub или установи подписанный .owh из файла.',
  publisher: 'Ключ издателя изменился или пакет предназначен для другого расширения.',
  incompatible: 'Роутер не соответствует требованиям расширения.',
  unavailable: 'В этой сборке доступно только описание.',
  dependency: 'Установи и включи совместимые зависимости.',
  version: 'Для установки нужна более новая версия. Для отката нужна сохранённая версия.',
  cancelled: '',
}
export function extensionMessage(code: string) {
  return reasons[code] ?? 'Не удалось проверить состояние расширений.'
}
