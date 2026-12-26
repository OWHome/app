<script setup lang="ts">
import { ChevronDown, Wifi, WifiOff } from '@lucide/vue'
import { demoStations, demoRadio, type Radio, aliases, type LiveData } from '@/entities/router'
import { computed } from 'vue'

const props = defineProps<{
  radios: Radio[]
  demo?: boolean
  at: number
  live?: LiveData
  scope?: string
}>()
const rows = computed(() => {
  const names = props.scope && props.live ? aliases(props.scope) : {}
  return props.radios.map((r, i) => {
    const measurements = props.live?.wifi[i]
    return {
      ...r,
      channels: measurements?.channels,
      ...(props.demo ? demoRadio(r.frequency, props.at) : {}),
      stations: props.demo
        ? demoStations(r.frequency)
        : (measurements?.stations.map((s) => ({
            ...s,
            name:
              names[s.id] ||
              props.live?.devices.find((d) => d.id === s.id)?.name ||
              'Устройство · ' + s.id.slice(-5),
          })) ?? []),
    }
  })
})
function band(frequency: number) {
  if (frequency < 3000) return '2,4'
  if (frequency < 5925) return '5'
  return '6'
}
function clients(count: number | null) {
  if (count === null) return 'Нет данных'
  const form = new Intl.PluralRules('ru').select(count)
  return count + ' ' + (form === 'one' ? 'клиент' : form === 'few' ? 'клиента' : 'клиентов')
}
</script>

<template>
  <section class="panel">
    <h2 class="headline mb-3">Wi-Fi</h2>
    <div v-if="!rows.length" class="sub flex items-center gap-3 py-5">
      <WifiOff :size="20" /> Нет данных о точках доступа
    </div>
    <div v-else class="divide-y divide-default">
      <details v-for="(r, i) in rows" :key="i" class="group/radio py-3 last:pb-0">
        <summary class="flex cursor-pointer items-center gap-3">
          <div
            class="grid size-10 shrink-0 place-content-center rounded-xl"
            :class="r.frequency < 3000 ? 'bg-upload/10 text-upload' : 'bg-brand/10 text-brand'"
          >
            <Wifi :size="21" />
          </div>
          <div
            class="grid grow items-center gap-x-3 gap-y-1 text-sm sm:grid-cols-[90px_1fr_100px_minmax(112px,1fr)]"
          >
            <strong>{{ band(r.frequency) }} ГГц</strong>
            <span class="sub"
              >Канал {{ r.channel }}<span v-if="r.width"> · {{ r.width }} МГц</span></span
            >
            <span class="font-semibold">{{ clients(r.clients) }}</span>
            <div v-if="r.busy != null" class="flex items-center gap-3">
              <div class="h-1.5 grow overflow-hidden rounded-full bg-elevated">
                <div
                  class="h-full rounded-full"
                  :class="r.busy >= 70 ? 'bg-amber-500' : 'bg-upload'"
                  :style="{ width: r.busy + '%' }"
                />
              </div>
              <span class="sub tabular-nums">Занято {{ r.busy }}%</span>
            </div>
            <span v-else class="sub sm:text-right">{{
              r.signal == null ? 'Нет замера' : r.signal + ' дБм'
            }}</span>
          </div>
          <ChevronDown :size="17" class="shrink-0 text-muted group-open/radio:rotate-180" />
        </summary>
        <div class="mt-4 rounded-xl bg-muted p-4 text-sm">
          <div class="sub flex flex-wrap gap-x-5 gap-y-2">
            <span>Частота · {{ r.frequency }} МГц</span
            ><span>Средний сигнал · {{ r.signal === null ? '—' : r.signal + ' дБм' }}</span
            ><span v-if="r.noise != null">Шум · {{ r.noise }} дБм</span>
          </div>
          <div
            v-for="(client, j) in r.stations"
            :key="j"
            class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-default pt-3 tabular-nums"
          >
            <b class="grow wrap-anywhere">{{ client.name }}</b><span>{{
              client.signal == null ? 'Нет замера сигнала' : client.signal + ' дБм'
            }}</span>
            <span v-if="client.rx != null || client.tx != null"
              >↓ {{ client.rx ?? '—' }}　↑ {{ client.tx ?? '—' }} Мбит/с</span
            >
            <span v-else class="sub">Драйвер не сообщил скорость</span>
          </div>
          <details v-if="r.channels?.length" class="mt-4">
            <summary class="cursor-pointer font-semibold text-brand">Соседние точки по каналам</summary>
            <div
              v-for="[channel, count] in r.channels"
              :key="channel"
              class="mt-2 flex items-center gap-4 text-xs"
            >
              <span class="w-20">Канал {{ channel }}</span>
              <div class="h-1.5 grow rounded-full bg-default">
                <div
                  class="h-full rounded-full bg-brand"
                  :style="{ width: (count / Math.max(...r.channels!.map((v) => v[1]))) * 100 + '%' }"
                />
              </div>
              {{ count }}
            </div>
          </details>
          <p v-if="live" class="sub mt-3">
            {{
              r.channels?.length
                ? 'Соседние точки взяты из кэша драйвера. Данные могут устареть.'
                : 'В кэше драйвера нет данных о соседних точках.'
            }}
            {{ r.busy == null ? 'Драйвер не сообщил загрузку канала.' : '' }}
            {{ r.noise == null ? 'Нет данных о шуме.' : '' }}
          </p>
          <p class="sub mt-3">
            {{
              demo || live
                ? 'Скорости показывают связь с роутером.'
                : 'Снимок содержит только сводные показатели.'
            }}
            Чем ближе сигнал к нулю, тем он сильнее.
          </p>
        </div>
      </details>
    </div>
  </section>
</template>
