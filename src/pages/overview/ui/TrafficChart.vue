<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowDownLeft, ArrowUpRight, ChartNoAxesCombined } from '@lucide/vue'
import { time, type LiveData, type Sample } from '@/entities/router'

const props = defineProps<{ samples: Sample[]; live: boolean; counters?: LiveData['counters'] }>()
const duration = ref(10)
const cursor = ref<number | null>(null)
const series = computed(() => {
  const end = props.samples.at(-1)?.at ?? 0
  return props.live ? props.samples.filter((p) => end - p.at <= duration.value * 60000) : props.samples
})
const active = computed(() => series.value[cursor.value ?? -1] ?? series.value.at(-1))
const peak = computed(() => Math.max(0.01, ...series.value.flatMap((p) => [p.down, p.up])))
const height = computed(() => {
  const step = 10 ** Math.floor(Math.log10(peak.value / 4))
  return Math.ceil(peak.value / (4 * step)) * 4 * step
})
const directions = [
  { key: 'down', name: 'Загрузка', icon: ArrowDownLeft, color: 'var(--brand)' },
  { key: 'up', name: 'Отдача', icon: ArrowUpRight, color: 'var(--upload)' },
] as const
const fmt = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 })
function x(i: number) {
  const a = series.value
  return (100 * (a[i].at - a[0].at)) / Math.max(1, a[a.length - 1].at - a[0].at)
}
const y = (v: number) => 100 - (100 * v) / height.value
function line(key: 'up' | 'down') {
  return series.value.map((p, i) => (i ? 'L' : 'M') + x(i) + ' ' + y(p[key])).join(' ')
}
function point(e: PointerEvent) {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  const relative = ((e.clientX - rect.left) * 100) / rect.width
  cursor.value = series.value.reduce(
    (best, _, i) => (Math.abs(x(i) - relative) < Math.abs(x(best) - relative) ? i : best),
    0,
  )
}
function step(n: number) {
  const end = series.value.length - 1
  cursor.value = Math.max(0, Math.min(end, (cursor.value ?? end) + n))
}
watch(duration, () => (cursor.value = null))
watch(
  () => series.value.length,
  (length) => {
    if (cursor.value !== null && cursor.value >= length) cursor.value = null
  },
)
</script>

<template>
  <section class="panel flex min-w-0 flex-col">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h2 class="headline">Скорость WAN</h2>
        <p v-if="counters?.port" class="sub">Счётчики порта {{ counters.port }}</p>
        <p v-else-if="counters?.approximate" class="text-xs text-warning">
          Системные счётчики могут занижать скорость
        </p>
      </div>
      <div v-if="live" class="segments" aria-label="Интервал графика">
        <button
          v-for="n in [10, 30, 60]"
          :key="n"
          class="segment px-2.5 text-xs"
          :aria-pressed="duration === n"
          @click="duration = n"
        >
          {{ n === 60 ? '1 час' : n + ' мин' }}
        </button>
      </div>
      <span v-else class="sub">{{ samples.length }} замеров</span>
    </div>
    <template v-if="active">
      <div
        v-if="series.length > 1"
        class="relative mt-6 mb-7 ml-10 min-h-28 flex-1 sm:min-h-[clamp(96px,calc(100dvh-550px),240px)] touch-pan-y outline-offset-8"
        tabindex="0"
        role="slider"
        aria-label="Время замера"
        aria-valuemin="0"
        :aria-valuemax="series.length - 1"
        :aria-valuenow="cursor ?? series.length - 1"
        :aria-valuetext="
          time(active.at) + ', ' + fmt.format(active.down) + ' и ' + fmt.format(active.up) + ' Мбит/с'
        "
        @pointermove="point"
        @pointerdown="point"
        @pointerleave="cursor = null"
        @blur="cursor = null"
        @keydown.left.prevent="step(-1)"
        @keydown.right.prevent="step(1)"
        @keydown.esc="cursor = null"
      >
        <div
          v-for="i in [0, 1, 2, 3, 4]"
          :key="i"
          class="absolute w-full border-t border-default"
          :style="{ top: i * 25 + '%' }"
        >
          <span class="absolute right-full -translate-y-1/2 pr-2 text-[11px] text-muted tabular-nums">{{
            (height * (1 - i / 4)).toLocaleString('ru-RU')
          }}</span>
        </div>
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          class="absolute size-full overflow-visible"
          aria-hidden="true"
        >
          <g v-for="d in directions" :key="d.key">
            <linearGradient :id="d.key" x1="0" y1="0" x2="0" y2="1">
              <stop :stop-color="d.color" stop-opacity=".13" />
              <stop offset="1" :stop-color="d.color" stop-opacity=".015" />
            </linearGradient>
            <path :d="line(d.key) + ' L100 100 L0 100 Z'" :fill="'url(#' + d.key + ')'" />
            <path
              :d="line(d.key)"
              fill="none"
              :stroke="d.color"
              stroke-width="2.1"
              vector-effect="non-scaling-stroke"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </g>
        </svg>
        <div
          v-if="cursor !== null"
          class="pointer-events-none absolute h-full border-l border-muted"
          :style="{ left: x(cursor) + '%' }"
        >
          <span
            :class="x(cursor) > 85 ? '-translate-x-full' : '-translate-x-1/2'"
            class="absolute -top-5 rounded bg-inverted px-1.5 py-0.5 text-xs text-inverted"
            >{{ time(active.at) }}</span
          >
          <i
            v-for="d in directions"
            :key="d.key"
            class="absolute size-3 -translate-1/2 rounded-full border-2 border-default"
            :style="{ top: y(active[d.key]) + '%', background: d.color }"
          />
        </div>
        <div
          class="absolute top-full mt-2 flex w-full justify-between text-[11px] text-muted tabular-nums"
        >
          <span
            v-for="t in [0, 0.25, 0.5, 0.75, 1]"
            :key="t"
            :class="{ 'hidden sm:block': t === 0.25 || t === 0.75 }"
            >{{ time(series[0].at + t * (series.at(-1)!.at - series[0].at)) }}</span
          >
        </div>
      </div>
      <div class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] font-bold tabular-nums">
        <span
          v-for="d in directions"
          :key="d.key"
          :style="{ color: d.color }"
          class="inline-flex items-center gap-1"
        >
          <component :is="d.icon" :size="17" class="rounded-full bg-current/10 p-0.5" />
          <span class="sr-only">{{ d.name }}</span>{{ fmt.format(active[d.key]) }} Мбит/с
        </span>
        <span class="sub ml-auto hidden sm:inline">{{ time(active.at) }}</span>
      </div>
    </template>
    <div v-else class="sub grid min-h-36 place-content-center justify-items-center gap-3 text-center">
      <ChartNoAxesCombined :size="30" /> Нет доступных замеров счётчиков WAN
    </div>
  </section>
</template>
