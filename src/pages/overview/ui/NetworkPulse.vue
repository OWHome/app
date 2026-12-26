<script setup lang="ts">
import { computed } from 'vue'
import { Activity, ChevronRight, Wifi } from '@lucide/vue'
import { demoRadio, type Snapshot } from '@/entities/router'
const props = defineProps<{
  data: Snapshot
  demo: boolean
  snapshot: boolean
  offline: boolean
  latency?: { web: number | null; dns: number | null }
}>()
defineEmits<{ open: [target: 'Диагностика' | 'wifi'] }>()
const bands = computed(() =>
  props.data.radios
    .map((r) => ({
      label: r.frequency < 3000 ? '2,4' : r.frequency < 5925 ? '5' : '6',
      busy: props.offline ? null : props.demo ? demoRadio(r.frequency, props.data.at).busy : r.busy,
      channel: r.channel,
    }))
    .sort((a, b) => a.label.localeCompare(b.label))
    .slice(0, 3),
)
function ms(n: number | null, dns = false) {
  if (n === null) return 'Нет ответа'
  if (!n) return dns ? '< 10 мс' : '< 1 мс'
  return n.toLocaleString('ru-RU', { maximumFractionDigits: 1 }) + ' мс'
}
</script>
<template>
  <section
    class="panel grid grid-cols-1 divide-y divide-default overflow-hidden p-0 sm:divide-x sm:divide-y-0 sm:p-0"
    :class="snapshot ? '' : 'sm:grid-cols-2'"
  >
    <button
      v-if="!snapshot"
      class="min-w-0 p-4 text-left transition-colors hover:bg-muted focus-visible:-outline-offset-4 sm:p-[18px]"
      @click="$emit('open', 'Диагностика')"
    >
      <h2 class="headline mb-3 flex items-center gap-2">
        <Activity class="text-brand" :size="18" /> Задержка
        <ChevronRight class="text-muted" :size="15" />
      </h2>
      <div v-if="latency && !offline" class="grid grid-cols-2 gap-3 tabular-nums">
        <div
          v-for="[title, value] of [
            ['Интернет', ms(latency.web)],
            ['DNS', ms(latency.dns, true)],
          ]"
          :key="title"
        >
          <div class="sub">{{ title }}</div>
          <strong class="text-lg tracking-tight text-highlighted">{{ value }}</strong>
        </div>
      </div>
      <p v-else class="sub min-h-11">
        {{
          offline
            ? 'Нет свежих данных'
            : data.wan === false
              ? 'Нет подключения WAN. Открой диагностику.'
              : 'Проверь связь с интернетом и время ответа DNS в диагностике.'
        }}
      </p>
    </button>
    <button
      class="min-w-0 p-4 text-left transition-colors hover:bg-muted focus-visible:-outline-offset-4 sm:p-[18px]"
      @click="$emit('open', 'wifi')"
    >
      <h2 class="headline mb-3 flex items-center gap-2">
        <Wifi class="text-brand" :size="18" /> Занятость Wi-Fi
        <ChevronRight class="text-muted" :size="15" />
      </h2>
      <div v-if="bands.length" class="grid gap-2">
        <div
          v-for="(b, i) in bands"
          :key="i"
          class="flex items-center gap-3 text-[13px] font-semibold tabular-nums"
          :title="'Канал ' + b.channel"
        >
          <span class="w-16">{{ b.label }} ГГц</span>
          <span class="h-1.5 flex-1 overflow-hidden rounded-full bg-elevated"
            ><span
              class="block h-full rounded-full"
              :class="(b.busy ?? 0) >= 70 ? 'bg-amber-500' : 'bg-brand'"
              :style="{ width: (b.busy ?? 0) + '%' }"
          /></span>
          <span class="w-10 text-right">{{ b.busy == null ? '—' : b.busy + '%' }}</span>
        </div>
      </div>
      <p v-else class="sub">Нет данных о радиомодулях</p>
    </button>
  </section>
</template>
