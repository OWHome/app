import { computed, ref, watch, type Ref } from 'vue'
import type { Snapshot } from './schema.ts'

export const periods = ['Сегодня', 'За месяц'] as const
export type Period = (typeof periods)[number]

const clients = [
  {
    name: 'Телевизор',
    frequency: 5180,
    signal: -50,
    rx: 866,
    tx: 650,
    day: [8.13, 0.12],
    month: [125.7, 1.4],
  },
  {
    name: 'Смартфон',
    frequency: 2437,
    signal: -64,
    rx: 144,
    tx: 72,
    day: [1.28, 0.42],
    month: [26.9, 8.5],
  },
  {
    name: 'Ноутбук',
    frequency: 5180,
    signal: -54,
    rx: 1201,
    tx: 960,
    day: [3.28, 1.45],
    month: [160.4, 29.3],
  },
  {
    name: 'Консоль',
    frequency: 5180,
    signal: -55,
    rx: 780,
    tx: 585,
    day: [0.54, 0.08],
    month: [36.9, 2.1],
  },
]

export function demoStations(frequency: number) {
  return clients.filter((client) => client.frequency === frequency)
}
export function demoRadio(frequency: number, at: number) {
  const high = frequency === 5180
  return {
    busy: Math.round((high ? 23 : 47) + 7 * Math.cos(at / 12000 + (high ? 1 : 0))),
    noise: high ? -96 : -91,
    channels: high
      ? [
          [36, 2],
          [44, 1],
          [149, 1],
        ]
      : [
          [1, 4],
          [6, 3],
          [11, 2],
        ],
  }
}

export function volume(gb: number) {
  if (gb < 0.000001) return Math.round(gb * 1e9).toLocaleString('ru-RU') + ' Б'
  if (gb < 0.001) return (gb * 1e6).toLocaleString('ru-RU', { maximumFractionDigits: 1 }) + ' КБ'
  const number = gb < 1 ? gb * 1000 : gb
  return (
    number.toLocaleString('ru-RU', { maximumFractionDigits: gb < 1 ? 0 : 2 }) + (gb < 1 ? ' МБ' : ' ГБ')
  )
}

export function latency(at: number) {
  const x = at / 1000
  const web = Math.round(16 + 3 * Math.cos(x / 7) + 2 * Math.sin(x / 3) + 12 * Math.cos(x / 13) ** 16)
  return {
    local: 1,
    peer: Math.round(4 + Math.cos(x / 9)),
    web,
    dns: Math.round(10 + 3 * Math.cos(x / 5)),
  }
}

export function useDemoDashboard(data: Ref<Snapshot>, isDemo: Ref<boolean>) {
  const traffic = ref(clients.map((c) => ({ Сегодня: [...c.day], 'За месяц': [...c.month] })))
  const measures = ref(Array.from({ length: 60 }, (_, i) => probe(data.value.at - (59 - i) * 1000)))

  function probe(at: number) {
    return { ...latency(at), at }
  }
  watch(
    () => data.value.at,
    (at, prev) => {
      if (!isDemo.value) return
      const sample = data.value.samples.at(-1)
      if (!sample) return
      const last = measures.value.at(-1)!
      if (at - last.at > 2500 || at <= last.at) measures.value = []
      measures.value = [...measures.value.slice(-59), probe(at)]
      const before = new Date(last.at)
      const now = new Date(at)
      const dayChanged = now.toDateString() !== before.toDateString()
      const monthChanged =
        now.getMonth() !== before.getMonth() || now.getFullYear() !== before.getFullYear()
      const seconds = Math.max(0, Math.min(1, (at - prev) / 1000))
      const weights = [5, 2, 3, 1]
      const total = weights.reduce((sum, n) => sum + n, 0)
      traffic.value.forEach((row, i) => {
        if (dayChanged) row['Сегодня'] = [0, 0]
        if (monthChanged) row['За месяц'] = [0, 0]
        const factor = (seconds * weights[i]) / Math.max(1, total) / 8000
        for (const period of periods) {
          row[period][0] += sample.down * factor
          row[period][1] += sample.up * factor
        }
      })
    },
  )
  return computed(() => {
    const devices = clients.map((d, i) => ({ name: d.name, traffic: traffic.value[i] }))
    const totals = periods.map((period) => {
      const down = devices.reduce((sum, d) => sum + d.traffic[period][0], 0)
      const up = devices.reduce((sum, d) => sum + d.traffic[period][1], 0)
      return { period, down, up }
    })
    return {
      devices,
      totals,
      measures: measures.value,
    }
  })
}
export type DemoDashboard = ReturnType<typeof useDemoDashboard>['value']
