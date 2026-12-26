import { reactive } from 'vue'
import { extensionMessage } from '../../../entities/extension/index.ts'

type ArchiveRow = {
  name: string
  state: 'waiting' | 'reading' | 'done' | 'error' | 'skipped'
  message: string
}

type Install = (archive: string, id?: string) => Promise<{ error?: string; label?: string }>

async function readArchive(file: File) {
  const bytes = new Uint8Array(await file.arrayBuffer())
  if (bytes.length !== file.size) throw Error()
  const parts: string[] = []
  for (let i = 0; i < bytes.length; i += 8192) {
    parts.push(String.fromCharCode(...bytes.subarray(i, i + 8192)))
  }
  return btoa(parts.join(''))
}

// Only file names and progress are reactive. Read and submit one package at a time.
export function createArchiveImport(begin: () => { install: Install; finish: () => void } | undefined) {
  let active: AbortController | undefined
  function reset() {
    active?.abort()
    active = undefined
    batch.rows = []
    batch.running = false
    batch.stopping = false
    batch.issue = ''
  }
  function stop() {
    if (!active) return
    batch.stopping = true
    active.abort()
  }
  async function start(files: readonly File[], id?: string) {
    if (active || !files.length) return
    const session = begin()
    if (!session) return
    const controller = new AbortController()
    active = controller
    batch.running = true
    batch.issue = ''
    batch.rows = []
    try {
      if (files.length > 64 || (id && files.length !== 1)) {
        batch.issue = id
          ? 'Для обновления модуля выбери один архив.'
          : 'Выбери до 64 архивов за один раз.'
        return
      }
      const rows = batch.rows
      for (const file of files) {
        const problem = !/\.(owh|zip)$/i.test(file.name)
          ? 'Нужен архив .owh или .zip.'
          : file.size < 1 || file.size > 384 * 1024
            ? 'Нужен непустой архив до 384 КиБ.'
            : ''
        rows.push({
          name: file.name,
          state: problem ? 'error' : 'waiting',
          message: problem || 'В очереди',
        })
      }
      // A dependency can appear later in the selection. Only retry after a successful
      // install and never repeat a rejected, damaged or already approved package.
      let pending = rows.flatMap((row, i) => (row.state === 'waiting' ? [i] : []))
      while (pending.length && !controller.signal.aborted) {
        let changed = false
        const deferred: number[] = []
        for (const index of pending) {
          if (controller.signal.aborted) break
          const row = rows[index]
          row.state = 'reading'
          row.message = 'Проверка…'
          let archive: string
          try {
            archive = await readArchive(files[index])
          } catch {
            row.state = 'error'
            row.message = 'Не удалось прочитать файл.'
            continue
          }
          if (controller.signal.aborted) break
          const { error, label } = await session.install(archive, id)
          if (error === 'dependency') {
            row.state = 'waiting'
            row.message = 'Ожидание зависимостей'
            deferred.push(index)
          } else if (error) {
            row.state = error === 'cancelled' ? 'skipped' : 'error'
            row.message = error === 'cancelled' ? 'Отменено' : extensionMessage(error)
          } else {
            row.state = 'done'
            row.message = label || 'Установлено'
            changed = true
          }
        }
        if (!changed) break
        pending = deferred
      }
      for (const row of rows) {
        if (row.state !== 'waiting' && row.state !== 'reading') continue
        row.state = controller.signal.aborted ? 'skipped' : 'error'
        row.message = controller.signal.aborted ? 'Пропущено' : extensionMessage('dependency')
      }
    } finally {
      if (active === controller) {
        active = undefined
        batch.running = false
        batch.stopping = false
        session.finish()
      }
    }
  }
  const batch = reactive({
    rows: [] as ArchiveRow[],
    issue: '',
    running: false,
    stopping: false,
    start,
    stop,
    clear: () => {
      if (!active) reset()
    },
  })
  return { batch, reset }
}

export type ArchiveImport = ReturnType<typeof createArchiveImport>['batch']
