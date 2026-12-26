<script setup lang="ts">
import { computed } from 'vue'
import { Cpu, MemoryStick, Thermometer } from '@lucide/vue'
import type { Snapshot } from '@/entities/router'

const { data } = defineProps<{ data: Snapshot }>()
const rows = computed(() => [
  { title: 'Процессор', icon: Cpu, value: data.cpu, unit: '%', color: 'var(--brand)' },
  {
    title: 'Оперативная память',
    icon: MemoryStick,
    value: Math.round(100 * (1 - data.available / data.memory)),
    unit: '%',
    color: 'var(--upload)',
  },
  {
    title: 'Температура',
    icon: Thermometer,
    value: data.temperature,
    unit: ' °C',
    color: 'var(--color-amber-500)',
  },
])
</script>

<template>
  <div class="space-y-4">
    <div v-for="row in rows" :key="row.title">
      <div class="mb-2 flex items-center gap-2 text-sm font-semibold">
        <component :is="row.icon" :size="16" class="text-muted" />{{ row.title }}
        <strong class="ml-auto text-highlighted tabular-nums">{{
          row.value === null
            ? row.unit === '%'
              ? 'Нет интервала'
              : 'Датчик недоступен'
            : row.value + row.unit
        }}</strong>
      </div>
      <div class="h-1.5 overflow-hidden rounded-full bg-elevated">
        <div
          class="h-full rounded-full transition-[width]"
          :style="{ width: Math.min(100, Math.max(0, row.value ?? 0)) + '%', background: row.color }"
        />
      </div>
    </div>
  </div>
</template>
