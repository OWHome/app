<script setup lang="ts">
import { computed } from 'vue'
import { CircleCheck, ChevronDown } from '@lucide/vue'
import { type DemoDashboard, time } from '@/entities/router'

const props = defineProps<{ demo: DemoDashboard }>()
const last = computed(() => props.demo.measures.at(-1)!)
const readings = computed(() => [
  ['До роутера', last.value.local + ' мс', 'Локальная сеть'],
  ['Провайдер', last.value.peer + ' мс', 'Шлюз WAN'],
  ['Интернет', last.value.web + ' мс', 'Потери · 0%'],
  ['DNS', last.value.dns + ' мс', 'Ответ сервера'],
])
const traces = [
  { key: 'web', name: 'Интернет', color: 'var(--upload)' },
  { key: 'dns', name: 'DNS', color: 'var(--brand)' },
] as const
function path(key: 'web' | 'dns') {
  const values = props.demo.measures
  return values
    .map((m, i) => {
      const y = m[key]
      if (y === null) return ''
      return (
        (i === 0 || values[i - 1][key] === null ? 'M' : 'L') +
        (i * 100) / Math.max(1, values.length - 1) +
        ' ' +
        (100 - y)
      )
    })
    .join(' ')
}
</script>
<template>
  <section class="panel">
    <div class="flex items-center justify-between gap-2">
      <h2 class="headline flex items-center gap-2">
        <CircleCheck class="shrink-0 text-upload" :size="20" />
        Интернет и DNS работают
      </h2>
      <span class="sub hidden sm:inline">{{ time(last.at) }}</span>
    </div>
    <dl class="my-5 grid grid-cols-2 gap-y-4 sm:grid-cols-4">
      <div
        v-for="[title, value, detail] in readings"
        :key="title"
        class="even:border-l even:pl-4 sm:not-first:border-l sm:not-first:pl-5 border-default"
      >
        <dt class="sub">{{ title }}</dt>
        <dd class="my-0.5 text-xl font-extrabold text-highlighted tabular-nums">{{ value }}</dd>
        <dd class="sub">{{ detail }}</dd>
      </div>
    </dl>
    <details class="group border-t border-default pt-3">
      <summary class="flex cursor-pointer items-center gap-2 text-sm font-bold text-brand">
        <ChevronDown class="group-open:rotate-180" :size="16" />График задержек
      </summary>
      <div class="mt-4 flex gap-5">
        <span v-for="trace in traces" :key="trace.key" class="sub flex items-center gap-2"
          ><i class="size-2 rounded-full" :style="{ background: trace.color }" />{{ trace.name }}</span
        >
      </div>
      <div class="relative mt-5 mb-2 ml-14 h-32">
        <div
          v-for="n in [0, 50, 100]"
          :key="n"
          class="absolute w-full border-t border-dashed border-default"
          :style="{ bottom: n + '%' }"
        >
          <span class="absolute right-full -translate-y-1/2 pr-2 text-xs whitespace-nowrap text-muted"
            >{{ n }} мс</span
          >
        </div>
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          class="absolute size-full"
          aria-label="Задержка интернета и ответа DNS в миллисекундах"
          role="img"
        >
          <path
            v-for="trace in traces"
            :key="trace.key"
            :d="path(trace.key)"
            fill="none"
            :stroke="trace.color"
            stroke-width="2"
            vector-effect="non-scaling-stroke"
            stroke-linejoin="round"
          />
        </svg>
      </div>
      <div class="sub ml-14 flex justify-between">
        <span>{{ time(demo.measures[0].at) }}</span><span>{{ time(last.at) }}</span>
      </div>
    </details>
  </section>
</template>
