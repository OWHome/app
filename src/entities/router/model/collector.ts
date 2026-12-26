import { snapshotSchema, type Sample } from './schema.ts'

export function decode(raw: string, at: number) {
  if (!raw.trimEnd().endsWith('\ndone') || raw.length > 262144) throw new Error('incomplete')
  const rows = raw
    .trimEnd()
    .split('\n')
    .map((line) => line.split('\t'))
  if (rows.slice(0, -1).some((row) => row.length !== 2)) throw new Error('invalid')
  const list = (name: string) => rows.filter(([key]) => key === name).map(([, value]) => value)
  const field = (name: string) => list(name)[0] || null
  const numbers = (name: string) => list(name).map((s) => s.trim().split(/ +/).map(Number))
  const [[ticks, idle], [end, idleEnd]] = numbers('cpu')
  const counters = numbers('counter')
  const samples: Sample[] = []
  for (let i = 1; i < counters.length; i++) {
    const [time, rx, tx] = counters[i]
    const [prev, rx0, tx0] = counters[i - 1]
    if (time <= prev || rx < rx0 || tx < tx0) {
      samples.length = 0
      continue
    }
    const factor = 8 / (time - prev) / 1e6
    samples.push({
      at: at - Math.round((counters.at(-1)![0] - time) * 1000),
      down: (rx - rx0) * factor,
      up: (tx - tx0) * factor,
    })
  }
  return snapshotSchema.parse({
    version: 1,
    at,
    samples,
    model: field('model') ?? 'OpenWrt',
    firmware: field('firmware') ?? '—',
    target: field('target'),
    wan: field('wan') === 'true' ? true : field('wan') === 'false' ? false : null,
    protocol: field('protocol'),
    uptime: Number(field('uptime') ?? NaN),
    cpu: end > ticks ? Math.round(100 * (1 - (idleEnd - idle) / (end - ticks))) : null,
    memory: Number(field('memory') ?? NaN),
    available: Number(field('available') ?? NaN),
    temperature: field('temp') ? Math.round(Number(field('temp')) / 1000) : null,
    radios: numbers('radio').map(([frequency, channel, width, clients, signal, busy, noise]) => ({
      frequency,
      channel,
      width: width || null,
      clients: Number.isFinite(clients) ? clients : null,
      busy: Number.isFinite(busy) ? busy : null,
      noise: Number.isFinite(noise) ? noise : null,
      signal: Number.isFinite(signal) ? signal : null,
    })),
  })
}
