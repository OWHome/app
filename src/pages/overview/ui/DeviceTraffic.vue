<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronUp } from '@lucide/vue'
import { periods, volume, type Period, modes, type Mode } from '@/entities/router'
const props = defineProps<{
  port?: string
  devices: { id?: string; name: string; mode?: Mode; traffic: Record<Period, number[]> }[]
}>()
const period = ref<Period>('Сегодня')
const all = ref(false)
const rows = computed(() =>
  props.devices
    .map((d) => {
      const [down, up] = d.traffic[period.value]
      return { ...d, down, up, total: down + up }
    })
    .sort((a, b) => b.total - a.total),
)
</script>
<template>
  <section class="panel">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <h2 class="headline">{{ port ? 'Аппаратный учёт WAN · ' + port : 'Трафик устройств' }}</h2>
      <div v-if="!port" class="segments">
        <button
          v-for="p in periods"
          :key="p"
          class="segment"
          :aria-pressed="period === p"
          @click="period = p"
        >
          {{ p }}
        </button>
      </div>
    </div>
    <p v-if="port" class="sub">
      В объём входят служебные данные порта. Разбивка по устройствам недоступна.
    </p>
    <p v-else-if="!rows.length" class="sub">Счётчики пока не зарегистрировали трафик устройств.</p>
    <div class="divide-y divide-default">
      <div
        v-for="d in rows.slice(0, all ? rows.length : 3)"
        :key="d.id ?? d.name"
        class="grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-2 py-3 text-sm sm:grid-cols-[170px_1fr_auto] xl:grid-cols-[180px_1fr_180px_90px]"
      >
        <div>
          <h3 class="font-bold wrap-anywhere">{{ d.name }}</h3>
          <span v-if="d.mode" class="sub">{{ modes[d.mode] }}</span>
          <span v-else class="sub">{{ d.id }}</span>
        </div>
        <div
          class="col-span-2 row-start-2 h-1.5 overflow-hidden rounded-full bg-elevated sm:col-span-1 sm:col-start-2 sm:row-start-1"
        >
          <div
            class="h-full rounded-full bg-brand"
            :style="{ width: (d.total / (rows[0].total || 1)) * 100 + '%' }"
          />
        </div>
        <span class="sub hidden text-right tabular-nums xl:block"
          >↓ {{ volume(d.down) }}　↑ {{ volume(d.up) }}</span
        >
        <div class="col-start-2 row-start-1 text-right tabular-nums sm:col-start-3 xl:col-start-4">
          <strong>{{ volume(d.total) }}</strong>
          <div class="mt-1 text-xs text-muted xl:hidden">
            ↓ {{ volume(d.down) }}　↑ {{ volume(d.up) }}
          </div>
        </div>
      </div>
    </div>
    <button
      v-if="rows.length > 3"
      class="mt-2 flex min-h-8 w-full items-center gap-1 rounded-lg hover:bg-brand/5 text-sm font-bold text-brand"
      :aria-expanded="all"
      @click="all = !all"
    >
      <component :is="all ? ChevronUp : ChevronDown" :size="16" />{{
        all ? 'Свернуть' : 'Все устройства · ' + rows.length
      }}
    </button>
    <slot />
  </section>
</template>
