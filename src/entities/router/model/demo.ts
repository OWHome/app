import type { Sample, Snapshot } from './schema.ts'

function sample(at: number): Sample {
  const x = at / 1000
  const peak = (s: number) => Math.pow((Math.cos(s) + 1) / 2, 4)
  return {
    at,
    down: 72 + 33 * Math.sin(x / 4) + 131 * peak(x * 0.33) + 48 * peak(x * 0.86) + 12 * Math.sin(x * 2),
    up: 14 + 8 * Math.cos(x * 0.36) + 35 * peak(x * 0.45) + 11 * peak(x * 1.53),
  }
}

export function demo(previous?: Snapshot): Snapshot {
  const at = Date.now()
  const t = at / 1000
  const samples = previous
    ? [
        ...previous.samples.filter(
          (p) => p.at >= at - 3600000 && Math.floor(p.at / 10000) < Math.floor(at / 10000),
        ),
        sample(at),
      ]
    : Array.from({ length: 360 }, (_, i) => sample(at - (359 - i) * 10000))
  return {
    version: 1,
    at,
    samples,
    model: 'OpenWrt One',
    firmware: '24.10.2',
    target: 'mediatek/filogic',
    uptime: previous ? previous.uptime + 1 : 381650,
    wan: true,
    protocol: 'dhcp',
    cpu: Math.round(14 + 6 * Math.sin(t * 0.44) + samples.at(-1)!.down * 0.03),
    memory: 1024 * 1024,
    available: Math.round(668000 + 9000 * Math.cos(t * 0.08)),
    temperature: Math.round(54 + 2 * Math.sin(t / 12)),
    radios: [
      { frequency: 5180, channel: 36, width: 80, clients: 3, signal: -53 },
      { frequency: 2437, channel: 6, width: 20, clients: 1, signal: -64 },
    ],
  }
}

export function duration(seconds: number) {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor(seconds / 3600) % 24
  return (days ? days + ' д ' : '') + hours + ' ч ' + (Math.floor(seconds / 60) % 60) + ' мин'
}

export function time(at: number) {
  return new Date(at).toLocaleTimeString('ru-RU', { hour12: false })
}
