<script setup lang="ts">
import { computed } from 'vue'
import { ChevronRight, Globe, MonitorSmartphone, Router, Wifi, Earth } from '@lucide/vue'
import { duration, type Snapshot } from '@/entities/router'

const props = defineProps<{
  data: Snapshot
  online?: number
  source: 'demo' | 'live' | 'snapshot'
  offline: boolean
  checked?: { internet: boolean; dns: boolean }
  service?: { name: string; title: string; detail: string }
}>()
defineEmits<{ open: [target: 'Диагностика' | 'Роутер' | 'Устройства' | 'service' | 'wifi'] }>()
const count = computed(() => {
  const radios = props.data.radios
  return radios.length && radios.every((r) => r.clients !== null)
    ? radios.reduce((sum, r) => sum + (r.clients ?? 0), 0)
    : null
})
const connection = computed(() => {
  if (props.offline) return ['Нет связи', 'Роутер недоступен']
  if (props.data.wan === false) return ['WAN отключён', 'Проверь подключение']
  const proto = props.data.protocol?.toUpperCase() || 'WAN'
  if (props.checked)
    return [
      props.checked.internet ? 'Есть связь' : 'Нет ответа',
      proto + (props.checked.dns ? ' · DNS работает' : ' · DNS не отвечает'),
    ]
  return [
    props.data.wan === null ? 'Нет данных' : 'WAN подключён',
    props.source === 'snapshot' ? proto + ' · Снимок' : proto + ' · Проверить связь',
  ]
})
</script>
<template>
  <section
    class="relative isolate grid grid-cols-2 overflow-hidden rounded-2xl bg-linear-to-br from-illustration via-canopy to-moss text-white sm:grid-cols-3"
    aria-label="Сводка сети"
  >
    <button
      class="summary-cell col-span-2 border-b border-white/15 sm:col-span-1 sm:border-0"
      @click="$emit('open', source === 'snapshot' ? 'Роутер' : 'Диагностика')"
    >
      <span><Earth /> {{ source === 'snapshot' ? 'WAN' : 'Интернет' }} <ChevronRight /></span>
      <strong>{{ connection[0] }}</strong>
      <small>{{ connection[1] }}</small>
    </button>
    <button v-if="service" class="summary-cell sm:border-l" @click="$emit('open', 'service')">
      <span
        ><Globe /><span class="truncate">{{ service.name }}</span
        ><ChevronRight
      /></span>
      <strong :title="service.title">{{ service.title }}</strong>
      <small :title="service.detail">{{ service.detail }}</small>
    </button>
    <button v-else class="summary-cell sm:border-l" @click="$emit('open', 'Роутер')">
      <span><Router /> Роутер <ChevronRight /></span>
      <strong :title="data.model">{{ data.model }}</strong>
      <small>OpenWrt {{ data.firmware }}</small>
    </button>
    <button
      class="summary-cell border-l"
      @click="$emit('open', source === 'snapshot' ? 'wifi' : 'Устройства')"
    >
      <span
        ><component :is="source === 'snapshot' ? Wifi : MonitorSmartphone" />{{
          source === 'snapshot' ? 'Wi-Fi' : 'Устройства'
        }}
        <ChevronRight
      /></span>
      <strong>{{
        offline
          ? '—'
          : online != null
            ? online + ' в сети'
            : count === null
              ? 'Нет данных'
              : count + ' по Wi-Fi'
      }}</strong>
      <small>{{ offline ? 'Последний замер' : 'В работе · ' + duration(data.uptime) }}</small>
    </button>
    <svg
      viewBox="0 0 1000 22"
      preserveAspectRatio="none"
      class="pointer-events-none absolute inset-x-0 bottom-0 -z-10 h-4 w-full text-glow/25"
      aria-hidden="true"
    >
      <path
        v-for="i in 11"
        :key="i"
        :d="'M230 32 Q500 ' + (-8 + i * 2) + ' 650 ' + (8 + i) + ' T1000 ' + (i * 2 - 5)"
        fill="none"
        stroke="currentColor"
        stroke-width=".8"
      />
    </svg>
  </section>
</template>
<style scoped>
@reference "../../../shared/styles/theme.css";
.summary-cell {
  @apply flex min-w-0 flex-col justify-center gap-1 border-white/20 px-4 py-4 text-left tabular-nums transition-colors hover:bg-white/5 focus-visible:-outline-offset-4 sm:px-5 sm:py-5 xl:px-6;
}
.summary-cell > span {
  @apply flex max-w-full items-center gap-1.5 text-xs font-bold text-glow sm:text-sm;
}
span :deep(svg) {
  @apply size-4 shrink-0;
}
strong {
  @apply max-w-full truncate text-lg leading-tight font-extrabold tracking-tight text-white sm:text-[22px] xl:text-2xl;
}
small {
  @apply max-w-full truncate text-xs font-medium text-white/85 sm:text-[13px];
}
</style>
