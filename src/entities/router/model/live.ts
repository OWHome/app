import { linkDetails } from './diagnostics.ts'
import { readMeter, wanCounters } from './meter.ts'
import { decode } from './collector.ts'
import type { Snapshot } from './schema.ts'

export interface Device {
  id: string
  name: string
  ip: string
  online: boolean
  frequency: number | null
  signal: number | null
}

const mac = /^(?:[\da-f]{2}:){5}[\da-f]{2}$/
function clients(rows: string[][]) {
  const result = new Map<string, Device>()
  for (const [kind, value] of rows) {
    if (!['station', 'lease', 'neighbor'].includes(kind)) continue
    const [address, a, b] = value.split(' ')
    const id = address.toLowerCase()
    if (!mac.test(id) || id === '00:00:00:00:00:00' || parseInt(id.slice(0, 2), 16) & 1) continue
    const item = result.get(id) ?? { id, name: '', ip: '', online: false, frequency: null, signal: null }
    if (kind === 'station') {
      if (+a >= 2000 && +a <= 7500) item.frequency = +a
      if (+b >= -150 && +b < 0) item.signal = +b
      item.online = true
    } else {
      if (!/^[\da-fA-F:.]{2,45}$/.test(a)) continue
      if (kind === 'lease' && b && /^[a-zA-Z0-9._-]{1,63}$/.test(b)) item.name = b
      const reachable = kind === 'neighbor' && b === 'REACHABLE'
      if (!item.ip || (reachable && (!a.includes(':') || item.ip.includes(':')))) item.ip = a
      item.online ||= reachable
    }
    result.set(id, item)
  }
  return [...result.values()].sort((a, b) => Number(b.online) - Number(a.online))
}

export function deviceList(devices: Device[], names: Record<string, string>, query: string) {
  const term = query.trim().toLowerCase()
  return devices
    .map((d) => ({ ...d, name: names[d.id] || d.name || 'Устройство · ' + d.id.slice(-5) }))
    .filter((d) => [d.name, d.id, d.ip].some((value) => value.toLowerCase().includes(term)))
}

export function decodeLive(raw: string, at: number, includeHistory = true) {
  const snapshot = decode(raw, at)
  const rows = raw
    .trimEnd()
    .split('\n')
    .slice(0, -1)
    .map((line) => line.split('\t'))
  const values = (key: string) =>
    rows
      .filter(([k]) => k === key)
      .map(([, s]) => s)
      .filter((v) => /^[\w. @:+~/-]{1,120}$/.test(v))
  const first = (key: string) => values(key)[0] ?? null
  const kb = (key: string) => (/^\d{1,12}$/.test(first(key) ?? '') ? Number(first(key)) : null)
  const counters = wanCounters(rows)
  const meter = readMeter(rows, at, counters)
  if (includeHistory && meter.report && snapshot.samples.length) {
    const firstAt = snapshot.samples[0].at
    snapshot.samples = [
      ...meter.report.history.filter((s) => s.at < firstAt),
      ...snapshot.samples,
    ].slice(-3600)
  }
  return {
    wifi: linkDetails(snapshot.radios, rows),
    counters,
    meter,
    snapshot,
    devices: clients(rows),
    system: {
      arch: first('arch'),
      manager: first('manager'),
      overlay: kb('overlay'),
      tmp: kb('tmp'),
      services: values('service'),
      packages: values('package'),
      zones: values('zone'),
      lan: first('lan'),
      wan: first('uplink'),
      ipv6: first('ipv6'),
      dns: first('dns'),
      feeds: kb('feeds'),
      sources: values('source'),
      conflicts: values('conflict'),
    },
  }
}
export type LiveData = ReturnType<typeof decodeLive>

export function mergeSamples(previous: Snapshot | undefined, next: Snapshot): Snapshot {
  if (
    !previous ||
    !next.samples.length ||
    previous.uptime > next.uptime ||
    previous.at >= next.at ||
    previous.model !== next.model ||
    previous.protocol !== next.protocol ||
    next.at - previous.at > 90000
  )
    return next
  const samples = previous.samples.filter((p) => p.at >= next.at - 3600000 && p.at < next.samples[0].at)
  return { ...next, samples: [...samples, ...next.samples].slice(-3600) }
}

export function aliases(scope: string): Record<string, string> {
  try {
    const values: unknown = JSON.parse(localStorage.getItem('devices.' + scope) ?? '{}')
    if (values && typeof values === 'object')
      return Object.fromEntries(
        Object.entries(values).filter(
          ([id, v]) => mac.test(id) && typeof v === 'string' && v.length <= 64,
        ),
      )
  } catch {}
  return {}
}
