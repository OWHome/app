<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChartNoAxesCombined, RefreshCw, Trash2 } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import DeviceTraffic from './DeviceTraffic.vue'
import { type LiveData, type MeterAction, type Mode } from '@/entities/router'
import type { Reply } from '@/features/router-session'

const props = defineProps<{
  data: LiveData
  names: Record<string, string>
  readonly?: boolean
  assignments?: { mac: string; mode: Mode }[]
  busy: boolean
  manage: (action: MeterAction) => Promise<Reply>
}>()
const emit = defineEmits<{ refresh: [] }>()
const message = ref('')
const pending = ref(false)
const report = computed(() => props.data.meter.report)
const state = computed(() => props.data.meter.state)
const counters = computed(() => props.data.counters)
const rows = computed(() =>
  (report.value?.clients ?? []).map((d) => ({
    ...d,
    name:
      props.names[d.id] ||
      props.data.devices.find((x) => x.id === d.id)?.name ||
      'Устройство · ' + d.id.slice(-5),
    mode: props.assignments
      ? (props.assignments.find((x) => x.mac === d.id)?.mode ?? 'direct')
      : undefined,
  })),
)
const notice = {
  off: 'Счётчики на роутере покажут объёмы WAN за день и месяц, а также трафик устройств. Они работают и при выключенном компьютере.',
  pending: 'Идёт пробное изменение. Проверь состояние через 35 секунд.',
  inactive: 'Показания устарели или недоступны. Проверь время, LAN и WAN на роутере.',
  conflict: 'Обнаружены чужие или изменённые файлы учёта. Установка остановлена.',
  unsupported: 'Сведения о службе учёта недоступны.',
  active: '',
}
const errors: Record<string, string> = {
  unsupportedMeter:
    'Нужны OpenWrt 25.12.7, стандартный мост LAN, активный WAN, локальный DNS, nftables с netdev и права root.',
  ethtool: 'Для аппаратного учёта установи ethtool на роутере и обнови данные.',
  offload: 'Не удалось прочитать аппаратные счётчики WAN. Проверь поддержку ethtool и выбор порта.',
  space: 'Нужно 512 КиБ в overlay, 2 МиБ в /tmp и 16 МиБ доступной ОЗУ.',
  clock: 'Сначала синхронизируй время роутера.',
  busy: 'Дождись завершения текущего действия.',
  conflict: notice.conflict,
  pending: notice.pending,
  stale: 'Состояние службы изменилось. Обнови данные перед повтором.',
}
const description = computed(() => {
  const { id, port, approximate } = counters.value
  if (state.value === 'off' || state.value === 'inactive') {
    if (approximate) return id === 'missing' ? errors.ethtool : errors.offload
    if (port)
      return state.value === 'off'
        ? `Порт ${port} поддерживает учёт WAN за день и месяц без отключения ускорения. Разбивки по устройствам не будет.`
        : `Перезапусти учёт, чтобы получать статистику с порта ${port} без разбивки по устройствам.`
  }
  return notice[state.value]
})
async function change(action: MeterAction) {
  if (pending.value || props.busy) return
  pending.value = true
  message.value = ''
  try {
    const result = await props.manage(action)
    if (result.error === 'cancelled') return
    if (!result.meterUpdated)
      message.value =
        errors[result.error ?? ''] ??
        'Не удалось подтвердить результат. Подожди 35 секунд и проверь состояние.'
    emit('refresh')
  } finally {
    pending.value = false
  }
}
</script>
<template>
  <DeviceTraffic v-if="report" :devices="rows" :port="counters.port">
    <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-default pt-3">
      <div class="min-w-0 flex-1 basis-64">
        <p class="sub">
          С {{ new Date(report.started).toLocaleString('ru-RU') }}. Сутки и месяц по времени роутера.
          <template v-if="!counters.port">
            Трафик устройств учитывает обмен с роутером, поэтому отличается от WAN.
          </template>
        </p>
        <p v-if="report.partial" class="mt-2 text-xs text-warning">
          Есть пропуски в данных за месяц. Возможны перезапуск, смена источника или сброс счётчика.
        </p>
      </div>
      <UButton
        v-if="!readonly"
        size="sm"
        color="neutral"
        variant="ghost"
        class="whitespace-nowrap"
        :disabled="busy || pending"
        @click="change('remove')"
        ><Trash2 :size="15" />Отключить учёт</UButton
      >
    </div>
  </DeviceTraffic>
  <section v-else class="panel flex flex-wrap items-center gap-4">
    <ChartNoAxesCombined class="text-brand" :size="24" />
    <div class="min-w-0 flex-1 basis-60">
      <h2 class="headline mb-1">Статистика трафика</h2>
      <p class="sub">{{ description }}</p>
    </div>
    <UButton
      v-if="state === 'off' && !counters.approximate"
      color="primary"
      variant="soft"
      class="whitespace-nowrap"
      :disabled="busy || pending"
      @click="change('install')"
      >Включить учёт</UButton
    >
    <template v-if="state === 'inactive'">
      <UButton
        v-if="!counters.approximate"
        color="neutral"
        variant="soft"
        :disabled="busy || pending"
        @click="change('restart')"
        ><RefreshCw :size="15" />Перезапустить</UButton
      >
      <UButton color="error" variant="ghost" :disabled="busy || pending" @click="change('remove')"
        >Удалить</UButton
      >
    </template>
    <UButton
      v-if="state !== 'off' || counters.approximate"
      color="neutral"
      variant="soft"
      :disabled="busy || pending"
      @click="emit('refresh')"
      >Обновить</UButton
    >
  </section>
  <p v-if="pending" role="status" class="sub">Проверяем счётчики и связь с роутером…</p>
  <p v-if="message" role="alert" class="rounded-xl bg-warning/10 p-4 text-sm">{{ message }}</p>
</template>
