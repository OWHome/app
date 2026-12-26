import { computed, ref, shallowRef, watch, type ComputedRef } from 'vue'
import type { ServiceHost, ServiceIntent } from '@openwrt-home/sdk'
import { errors, serviceState, type ServiceState } from './client.ts'

export function useService(host: ServiceHost, scope: ComputedRef<string | undefined>) {
  const state = shallowRef<ServiceState>()
  const action = ref('')
  const issue = ref('')
  const note = ref('')
  const uncertain = ref(false)
  let generation = 0
  const label = computed(() => {
    const s = state.value
    if (!s || s.reason || uncertain.value) return 'Нет подтверждения'
    if (s.repair) return 'Требуется восстановление'
    if (!s.installed) return 'Нужен профиль'
    if (!s.enabled) return 'Выключен вручную'
    return s.connected ? 'Сервер доступен' : 'Нет связи с сервером'
  })
  const request = async (intent: Exclude<ServiceIntent, { action: 'predict' }>, silent = false) => {
    const read = intent.action === 'status'
    if (
      !scope.value ||
      action.value ||
      (!read && (!state.value || state.value.reason || uncertain.value))
    )
      return false
    const ticket = generation
    action.value = intent.action
    if (!silent) {
      note.value = ''
      issue.value = ''
    }
    try {
      const reply = await host(intent)
      if (ticket !== generation) return false
      const result = serviceState.safeParse(reply.service)
      if (reply.error || !result.success) {
        const code = reply.error || 'uncertain'
        if (code === 'busy' && silent) return false
        if (code === 'cancelled') return false
        if (
          read ||
          ['uncertain', 'pending', 'stale', 'serviceDown', 'offline', 'helper', 'probeFailed'].includes(
            code,
          )
        )
          uncertain.value = true
        issue.value = errors[code] ?? 'Не удалось проверить результат. Обнови состояние.'
        return false
      }
      const previous = uncertain.value
      state.value = result.data
      uncertain.value = false
      if (!silent || previous || result.data.reason) issue.value = errors[result.data.reason ?? ''] ?? ''
      if (intent.action === 'checkGuard') {
        const counts = result.data.probe
        if (!counts) issue.value = errors.probeFailed!
        else if (counts.escapes)
          issue.value =
            'Основное правило пропустило пакеты, их остановил резервный фильтр. Проверь firewall. Пакетов · ' +
            counts.escapes
        else if (!counts.ipv4 && !counts.ipv6 && !counts.dns)
          issue.value =
            'Режим восстановлен. За время проверки не было подходящих пакетов. Повтори проверку и открой сайт с выбранного устройства.'
        else
          note.value =
            'Режим восстановлен. Прямой выход для проверенных пакетов заблокирован. IPv4 · ' +
            counts.ipv4 +
            '  IPv6 · ' +
            counts.ipv6 +
            '  DNS к роутеру · ' +
            counts.dns
        return !issue.value
      }
      if (!read)
        note.value =
          intent.action === 'remove'
            ? 'Служба и её настройки удалены с роутера.'
            : 'Роутер подтвердил настройки после проверки связи.'
      else if (result.data.outcome === 'reverted') note.value = 'Роутер вернул предыдущие настройки.'
      return !result.data.reason
    } finally {
      if (ticket === generation) action.value = ''
    }
  }
  watch(
    scope,
    (value) => {
      generation++
      state.value = undefined
      action.value = ''
      issue.value = ''
      note.value = ''
      uncertain.value = false
      if (value) void request({ action: 'status' })
    },
    { flush: 'post', immediate: true },
  )
  return { state, action, issue, note, uncertain, label, request }
}
