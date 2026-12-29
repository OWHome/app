import type { Sample } from './schema.ts'
import type { Period } from './dashboard.ts'

export type MeterAction = 'install' | 'restart' | 'remove'
export type ClientTraffic = { id: string; traffic: Record<Period, number[]> }
type MeterReport = {
  totals: { period: Period; down: number; up: number }[]
  clients: ClientTraffic[]
  day: string
  started: number
  partial: boolean
  history: Sample[]
}
export type Meter = {
  state: 'off' | 'active' | 'inactive' | 'pending' | 'conflict' | 'unsupported'
  report?: MeterReport
}

const natural = (s: string) => /^\d{1,16}$/.test(s) && Number.isSafeInteger(Number(s))
const hardware = /^hw:([A-Za-z0-9_][A-Za-z0-9_.-]{0,14}):(?:mac|mt7530|qca8k|mv88e6xxx|mtk):\d{1,10}$/

export function wanCounters(rows: string[][]) {
  const ids = rows.filter(([key]) => key === 'wanSource')
  const id = ids.length === 0 ? 'system' : ids.length === 1 ? ids[0][1] : 'unavailable'
  const port = hardware.exec(id)?.[1]
  return {
    id,
    port,
    approximate: !port && id !== 'system',
  }
}
function trend(lines: string[], now: number, at: number): Sample[] {
  const history: Sample[] = []
  let last: number[] | undefined
  if (lines.length > 121) return []
  for (const line of lines) {
    const values = line.split(' ')
    if (values.length !== 4 || !values.every(natural)) return []
    const current = values.map(Number)
    const [stamp, idx, rx, tx] = current
    if (last) {
      const elapsed = stamp - last[0]
      if (elapsed < 0 || elapsed > 90 || idx !== last[1] || rx < last[2] || tx < last[3])
        history.length = 0
      else if (elapsed > 0 && stamp <= now && now - stamp <= 3600) {
        const scale = 8 / elapsed / 1e6
        const down = (rx - last[2]) * scale,
          up = (tx - last[3]) * scale
        const time = at - (now - stamp) * 1000
        if (time >= 0 && down <= 1e7 && up <= 1e7) history.push({ at: time, down, up })
      }
    }
    last = current
  }
  return history
}

// A missing or corrupt optional meter never prevents reading the rest of the router.
export function readMeter(rows: string[][], at: number, counters = wanCounters(rows)): Meter {
  const list = (name: string) => rows.filter(([key]) => key === name).map(([, value]) => value)
  const state = list('meter')
  const invalid: Meter = { state: 'inactive' }
  if (state.length !== 1) return { state: 'unsupported' }
  switch (state[0]) {
    case 'off':
    case 'inactive':
    case 'conflict':
    case 'pending':
      return { state: state[0] }
    case 'active':
      break
    default:
      return invalid
  }
  const sources = list('meterSource')
  if (
    counters.approximate ||
    (counters.port ? sources.length !== 1 || sources[0] !== counters.id : sources.length > 0)
  )
    return invalid
  const meta = list('period')
  if (meta.length !== 1) return invalid
  const fields = meta[0].split(' ')
  if (
    fields.length !== 5 ||
    !fields.every(natural) ||
    !/^20\d\d(0[1-9]|1[012])(0[1-9]|[12]\d|3[01])$/.test(fields[0])
  )
    return invalid
  const [, timestamp, started, partial, now] = fields.map(Number)
  if (
    started > timestamp ||
    timestamp > now ||
    now - timestamp > 90 ||
    partial > 1 ||
    started < 1700000000 ||
    now > 4102444800
  )
    return invalid
  const totals: MeterReport['totals'] = []
  const clients: ClientTraffic[] = []
  const seen = new Set<string>()
  for (const line of list('usage')) {
    const [id, ...data] = line.split(' ')
    if (seen.has(id) || seen.size >= 513 || data.length !== 4 || !data.every(natural)) return invalid
    seen.add(id)
    const [down, up, monthDown, monthUp] = data.map((x) => Number(x) / 1e9)
    if (down > monthDown || up > monthUp) return invalid
    if (id === 'WAN') {
      totals.push({ period: 'Сегодня', down, up }, { period: 'За месяц', down: monthDown, up: monthUp })
      continue
    }
    if (counters.port) return invalid
    if (!/^[a-f0-9][02468ace](?::[a-f0-9]{2}){5}$/.test(id) || id === '00:00:00:00:00:00') return invalid
    clients.push({ id, traffic: { Сегодня: [down, up], 'За месяц': [monthDown, monthUp] } })
  }
  if (!totals.length) return invalid
  return {
    state: 'active',
    report: {
      totals,
      clients,
      day: fields[0],
      started: started * 1000,
      partial: !!partial,
      history: trend(list('trend'), now, at),
    },
  }
}
