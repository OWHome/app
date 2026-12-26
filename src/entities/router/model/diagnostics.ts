import { z } from 'zod'
import type { Radio } from './schema.ts'

const ms = z.number().finite().min(0).max(30000)
const ping = z
  .strictObject({ ms: ms.nullable(), replies: z.int().min(0).max(3) })
  .refine((p) => (p.ms !== null) === p.replies > 0)
const resolution = z
  .strictObject({ ok: z.boolean(), ms: ms.nullable() })
  .refine((r) => r.ok === (r.ms !== null))
export const diagnostic = z.strictObject({
  local: ms,
  wan: z.boolean().nullable(),
  gateway: ping.nullable(),
  internet: ping,
  dns: resolution,
  service: resolution.optional(),
})
export type Diagnostic = z.infer<typeof diagnostic>
export type FailureType = 'wan' | 'dns' | 'internet' | 'service'
type Health = Partial<Record<FailureType, boolean | null>>
export type Outage = { type: FailureType; start: number; last: number; end: number | null | 'unknown' }

// Only observed samples. A sleeping Mac, disabled feature or a long gap is
// not evidence of an ongoing fault or a recovery.
export function recordHealth(previous: Outage[], at: number, values: Health): Outage[] {
  const list = previous.map((e) => ({ ...e }))
  for (const type of Object.keys(values) as FailureType[]) {
    const value = values[type]
    let open = list.find((e) => e.type === type && e.end === null)
    if (open && (at - open.last > 90000 || at < open.last || value == null)) {
      open.end = 'unknown'
      open = undefined
    }
    if (value === false) {
      if (open) open.last = at
      else list.unshift({ type, start: at, last: at, end: null })
    } else if (open) open.end = at
  }
  return list.slice(0, 32)
}

type Station = { id: string; signal: number | null; rx: number | null; tx: number | null }
type RadioReading = { stations: Station[]; channels: [number, number][] }
function group(mhz: number) {
  return mhz < 3000 ? 2 : mhz < 5925 ? 5 : 6
}
function channel(f: number) {
  if (f === 2484) return 14
  if (f === 5935) return 2
  if (f >= 2412 && f <= 2472) return (f - 2407) / 5
  if (f >= 5005 && f <= 5895) return (f - 5000) / 5
  if (f >= 5955 && f <= 7115) return (f - 5950) / 5
  return 0
}

export function linkDetails(radios: Radio[], rows: string[][]): RadioReading[] {
  const results: RadioReading[] = radios.map(() => ({ stations: [], channels: [] }))
  const speed = (v: string) => (/^\d{1,5}(\.\d+)?$/.test(v) && +v > 0 ? +v : null)
  for (const [key, value] of rows) {
    if (key === 'station') {
      const [id, f, signal, received, sent, index] = value.split(' ')
      if (
        !/^[a-f0-9][02468ace](?::[a-f0-9]{2}){5}$/i.test(id) ||
        id === '00:00:00:00:00:00' ||
        !/^\d{1,2}$/.test(index) ||
        radios[+index]?.frequency !== +f
      )
        continue
      const stations = results[+index].stations
      if (stations.length >= 512 || stations.some((s) => s.id === id.toLowerCase())) continue
      // The AP reports from its own perspective. Show client download and upload.
      stations.push({
        id: id.toLowerCase(),
        signal: +signal < 0 && +signal >= -150 ? +signal : null,
        rx: speed(sent),
        tx: speed(received),
      })
    } else if (key === 'channel') {
      const [index, freq, n] = value.split(' ').map(Number)
      const radio = radios[index]
      const number = channel(freq)
      if (
        !radio ||
        group(radio.frequency) !== group(freq) ||
        !Number.isInteger(number) ||
        number <= 0 ||
        !Number.isInteger(n) ||
        n < 1 ||
        n > 4096
      )
        continue
      if (results[index].channels.length < 128) results[index].channels.push([number, n])
    }
  }
  for (const item of results) item.channels.sort(([a], [b]) => a - b)
  return results
}
