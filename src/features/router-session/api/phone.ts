import type { Bridge, Command, Reply } from '../model/sources.ts'

export type PhoneInputKind = 'key' | 'file' | 'subscription' | 'telegram'
export interface PhoneInput {
  text: string
  refresh?: boolean
}
export type CollectPhoneInput = (kind: PhoneInputKind, code?: string) => Promise<PhoneInput | undefined>
type Wire = { op: string } & Record<string, unknown>
interface Response {
  issue?: string
  ticket?: string
  summary?: string
  phase?: 'running' | 'trial' | 'done'
  dashboard?: Reply
}

export function activePhonePanel() {
  return (
    location.protocol === 'https:' && location.port === '28443' && location.pathname === '/dashboard/'
  )
}

async function request(action: string, extra: Record<string, unknown> = {}): Promise<Response> {
  const result = await fetch('/api', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    cache: 'no-store',
    redirect: 'error',
    body: JSON.stringify({ action, ...extra }),
  })
  if (result.status === 401) return { issue: 'disconnected' }
  if (result.status === 429) return { issue: 'busy' }
  if (!result.headers.get('content-type')?.includes('application/json')) return { issue: 'denied' }
  const body: Response = await result.json()
  return result.ok ? body : { issue: body.issue || 'offline' }
}

function pause() {
  return new Promise<void>((resolve) => window.setTimeout(resolve, 750))
}

async function finish(ticket: string): Promise<Reply> {
  const deadline = Date.now() + 180_000
  let confirmed = false
  while (Date.now() < deadline) {
    const next = await request('dashboard-status', { ticket })
    if (next.issue) return { error: next.issue }
    if (next.phase === 'done') return next.dashboard ?? { error: 'uncertain' }
    if (next.phase === 'trial' && !confirmed) {
      // If the user leaves the page, the trial expires on the router.
      if (document.hidden) return { error: 'uncertain' }
      const result = await request('dashboard-confirm', { ticket })
      if (result.issue) return { error: result.issue }
      if (result.phase === 'done') return result.dashboard ?? { error: 'uncertain' }
      confirmed = true
    }
    await pause()
  }
  return { error: 'uncertain' }
}

async function prepare(command: Command, collect: CollectPhoneInput): Promise<Wire | Reply> {
  switch (command.op) {
    case 'disconnect':
    case 'last':
      return {}
    case 'connect':
    case 'refresh':
      return { op: 'read' }
    case 'forget':
    case 'mobile':
      return { error: 'denied' }
    case 'diagnose':
      return { op: 'diagnose', checkService: command.checkService }
    case 'backups': {
      const { op, ...backup } = command
      return { op, backup }
    }
    case 'extensions': {
      const { op, ...change } = command
      if (change.action === 'github') {
        return { op, extension: { action: 'install', id: change.id }, repository: change.repository }
      }
      if (change.action === 'file') {
        return { op, extension: { action: 'install', id: change.id, archive: change.archive } }
      }
      return { op, extension: change }
    }
    case 'service': {
      const { op, ...service } = command
      if (service.action === 'import') {
        const input = await collect(service.source)
        if (!input) return { error: 'cancelled' }
        return {
          op,
          service: {
            action: service.source === 'subscription' ? 'subscription' : 'import',
            text: input.text,
            refresh: input.refresh,
          },
        }
      }
      if (
        service.action === 'updateRU' &&
        !window.confirm('Роутер загрузит проверенный список RU с GitHub. Продолжить?')
      )
        return { error: 'cancelled' }
      return { op, service }
    }
    case 'telegram': {
      const { op, ...telegram } = command
      if (telegram.action === 'pair') {
        const letters = Array.from(crypto.getRandomValues(new Uint8Array(16)), (n) =>
          n.toString(16).padStart(2, '0'),
        ).join('')
        const issued = Math.floor(Date.now() / 1000)
        const input = await collect('telegram', letters)
        if (!input) return { error: 'cancelled' }
        return { op, telegram: { action: 'pair', pair: { token: input.text, code: letters, issued } } }
      }
      return { op, telegram }
    }
    case 'dns':
    case 'sqm':
    case 'meter': {
      const { op, ...intent } = command
      return { op, [op]: intent }
    }
  }
}

export function phoneBridge(collect: CollectPhoneInput): Bridge {
  return async (command) => {
    const next = await prepare(command, collect)
    if (!('op' in next)) return next
    const plan = await request('dashboard', { dashboard: next })
    if (plan.issue) return { error: plan.issue }
    if (plan.dashboard) return plan.dashboard
    if (!plan.ticket || !plan.summary) return { error: 'uncertain' }
    if (!window.confirm(plan.summary)) return { error: 'cancelled' }
    const result = await request('dashboard-apply', { ticket: plan.ticket })
    if (result.issue) return { error: result.issue }
    if (!result.ticket) return { error: 'uncertain' }
    return finish(result.ticket)
  }
}

export async function phoneLogout() {
  const response = await request('logout')
  if (response.issue && response.issue !== 'disconnected') return false
  location.assign('/')
  return true
}
