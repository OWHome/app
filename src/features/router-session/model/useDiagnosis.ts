import { computed, ref, shallowRef, watch, type ComputedRef } from 'vue'
import {
  diagnostic,
  recordHealth,
  type Diagnostic,
  type Outage,
} from '../../../entities/router/index.ts'
import type { Reply } from './sources.ts'

export type TimedDiagnosis = Diagnostic & { at: number }
type Observation =
  { at: number; scope: string; wan: boolean | null; service: boolean | null } | undefined
export function useDiagnosis(observation: ComputedRef<Observation>, measure: () => Promise<Reply>) {
  const events = shallowRef<Outage[]>([])
  const checks = shallowRef<TimedDiagnosis[]>([])
  const problem = ref('')
  const running = ref(false)
  let generation = 0
  watch(
    () => observation.value?.scope,
    () => {
      generation++
      events.value = []
      checks.value = []
      problem.value = ''
      running.value = false
    },
    { flush: 'sync' },
  )
  watch(
    observation,
    (sample) => {
      if (!sample) return
      events.value = recordHealth(events.value, sample.at, { wan: sample.wan, service: sample.service })
    },
    { immediate: true },
  )
  async function run() {
    if (!observation.value || running.value) return
    const ticket = generation
    running.value = true
    problem.value = ''
    try {
      const result = await measure()
      if (ticket !== generation || result.error === 'cancelled') return
      const parsed = diagnostic.safeParse(result.diagnostic)
      if (result.error || !parsed.success) {
        problem.value =
          result.error === 'busy'
            ? 'Идёт другое действие. Повтори проверку после завершения.'
            : 'Не удалось выполнить проверку. Проверь подключение по SSH и наличие ping, ip и nslookup на роутере.'
        return
      }
      const at = Date.now()
      checks.value = [...checks.value.slice(-29), { ...parsed.data, at }]
      events.value = recordHealth(events.value, at, {
        dns: parsed.data.dns.ok,
        internet: parsed.data.internet.replies > 0,
      })
    } finally {
      if (ticket === generation) running.value = false
    }
  }
  return computed(() => ({
    history: checks.value,
    events: events.value,
    running: running.value,
    problem: problem.value,
    run,
  }))
}
