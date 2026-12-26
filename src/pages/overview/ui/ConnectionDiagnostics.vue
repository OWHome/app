<script setup lang="ts">
import { computed } from 'vue'
import { Activity, RefreshCw } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import { time, type LiveData, type FailureType } from '@/entities/router'
import type { useDiagnosis } from '@/features/router-session'
const props = defineProps<{
  data: LiveData
  diagnosis: ReturnType<typeof useDiagnosis>['value']
  busy: boolean
  service?: string
  serviceName?: string
}>()
const last = computed(() => props.diagnosis.history.at(-1))
const system = computed(() => props.data.system)
const labels: Record<FailureType, string> = {
  wan: 'WAN отключён',
  service: 'Служба недоступна',
  dns: 'Нет ответа DNS',
  internet: 'Нет ответа на ping',
}
const ms = (v: number | null, resolver = false) =>
  v === null
    ? 'Нет ответа'
    : v === 0
      ? resolver
        ? '< 10 мс'
        : '< 1 мс'
      : v.toLocaleString('ru-RU', { maximumFractionDigits: 2 }) + ' мс'
const rows = computed(() => {
  const d = last.value
  if (!d) return []
  const loss = (n: number) => 'Ответов · ' + n + ' из 3'
  const items = [
    ['До роутера', ms(d.local), 'Среднее по SSH'],
    [
      'Шлюз WAN',
      d.gateway ? ms(d.gateway.ms) : 'Нет адреса',
      d.gateway ? loss(d.gateway.replies) : 'Не определён',
    ],
    ['Внешний адрес', ms(d.internet.ms), loss(d.internet.replies)],
    ['DNS', ms(d.dns.ms, true), 'Локальный резолвер'],
  ]
  if (props.service && d.service)
    items.push(['DNS · ' + props.serviceName, ms(d.service.ms, true), 'Ответ службы'])
  return items
})
</script>
<template>
  <section class="panel">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <h2 class="headline flex items-center gap-2">
        <Activity class="text-brand" :size="20" />Диагностика подключения
      </h2>
      <UButton
        class="whitespace-nowrap"
        variant="soft"
        :disabled="busy || diagnosis.running"
        @click="diagnosis.run()"
        ><RefreshCw :size="15" :class="diagnosis.running ? 'animate-spin' : ''" />{{
          diagnosis.running ? 'Проверяем связь…' : 'Проверить связь'
        }}</UButton
      >
    </div>
    <div class="flex flex-wrap gap-3 text-sm">
      <div class="min-w-36 flex-1 rounded-xl bg-muted p-3">
        <span class="sub mb-1 block">Интерфейс WAN</span
        ><b>{{
          data.snapshot.wan === null ? 'Нет данных' : data.snapshot.wan ? 'Поднят' : 'Отключён'
        }}</b>
      </div>
      <div class="min-w-36 flex-1 rounded-xl bg-muted p-3">
        <span class="sub mb-1 block">Служба DNS</span><b>{{ system.dns ?? 'Не определена' }}</b>
      </div>
      <div class="min-w-36 flex-1 rounded-xl bg-muted p-3">
        <span class="sub mb-1 block">Межсетевой экран</span
        ><b>{{ system.services.includes('fw4') ? 'Обнаружен fw4' : 'Нет данных' }}</b>
      </div>
      <div v-if="service" class="min-w-36 flex-1 rounded-xl bg-muted p-3">
        <span class="sub mb-1 block">{{ serviceName }}</span><b>{{ service }}</b>
      </div>
    </div>
    <p v-if="diagnosis.problem" role="alert" class="mt-3 text-sm text-warning">
      {{ diagnosis.problem }}
    </p>
    <template v-if="last">
      <h3 class="mt-4 text-sm font-bold">Последняя проверка · {{ time(last.at) }}</h3>
      <dl class="my-4 grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-5">
        <div v-for="[title, value, detail] in rows" :key="title">
          <dt class="sub">{{ title }}</dt>
          <dd
            class="my-1 text-lg font-bold tabular-nums"
            :class="value === 'Нет ответа' ? 'text-warning' : 'text-highlighted'"
          >
            {{ value }}
          </dd>
          <dd class="sub">{{ detail }}</dd>
        </div>
      </dl>
      <p class="sub">
        Отсутствие ответа на ping может быть связано с блокировкой ICMP. DNS может ответить из кэша.
        Скорость загрузки эта проверка не измеряет.
      </p>
    </template>
    <p v-else class="sub mt-3">Проверка отправит ping на шлюз и 1.1.1.1 и запросит example.com у DNS.</p>
    <details v-if="diagnosis.history.length > 1" class="mt-4 text-sm">
      <summary class="cursor-pointer font-bold text-brand">
        Замеры за сеанс · {{ diagnosis.history.length }}
      </summary>
      <div
        v-for="sample in diagnosis.history.slice().reverse()"
        :key="sample.at"
        class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 tabular-nums"
      >
        <span class="sub">{{ time(sample.at) }}</span>
        <div class="h-1.5 min-w-16 flex-1 rounded-full bg-muted">
          <div
            class="h-full rounded-full bg-upload"
            :style="{ width: Math.min(100, (sample.internet.ms ?? 0) / 2) + '%' }"
          />
        </div>
        <span>Ping · {{ ms(sample.internet.ms) }}</span
        ><span>DNS · {{ ms(sample.dns.ms, true) }}</span>
        <span v-if="sample.service && service"
          >{{ serviceName }} · {{ ms(sample.service.ms, true) }}</span
        >
      </div>
    </details>
    <details v-if="diagnosis.events.length" class="mt-4 text-sm">
      <summary class="cursor-pointer font-bold text-brand">
        Сбои за сеанс · {{ diagnosis.events.length }}
      </summary>
      <p class="sub mt-2">
        Учитываются только наблюдаемые ответы. Внешний адрес и DNS проверяются по кнопке.
      </p>
      <div
        v-for="e in diagnosis.events"
        :key="e.type + e.start"
        class="mt-3 flex flex-wrap justify-between gap-2 tabular-nums"
      >
        <b>{{ labels[e.type] }}</b>
        <span class="sub"
          >{{ time(e.start) }} ·
          {{
            e.end === 'unknown'
              ? 'дальше нет данных'
              : e.end === null
                ? 'последний сбой в ' + time(e.last)
                : 'восстановление в ' + time(e.end)
          }}</span
        >
      </div>
    </details>
    <p v-if="system.conflicts.length" class="sub mt-3">
      При настройке сети учитывай обнаруженные службы · {{ system.conflicts.join(', ') }}.
    </p>
  </section>
</template>
