<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { z } from 'zod'
import { ArchiveRestore, Save, Trash2 } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import type { BackupKind, BackupAction, Reply } from '@/features/router-session'

const props = defineProps<{
  dns: boolean
  serviceName?: string
  busy: boolean
  phone?: boolean
  manage: (intent: BackupAction) => Promise<Reply>
}>()
const emit = defineEmits<{ restored: [kind: 'dns' | 'service'] }>()
const stamp = z.number().finite().min(0).max(8.64e15).optional()
const schema = z.strictObject({ dns: stamp, service: stamp, previousService: stamp, previousDNS: stamp })
const copies = ref<z.infer<typeof schema>>({})
const running = ref(false)
const loaded = ref(false)
const note = ref('')
const issue = ref('')
const rows = computed(() =>
  (
    [
      { label: 'Правила DNS', key: 'dns', previous: 'previousDNS', enabled: props.dns },
      {
        label: 'Настройки · ' + (props.serviceName || 'Служба'),
        key: 'service',
        previous: 'previousService',
        enabled: !!props.serviceName,
      },
    ] as const
  )
    .map((row) => ({
      ...row,
      items: [row.key, row.previous].filter((k) => copies.value[k] !== undefined),
    }))
    .filter((r) => r.enabled || r.items.length),
)
const errors: Record<string, string> = {
  backupStorage:
    'Не удалось сохранить или удалить копию. Проверь доступ к защищённому хранилищу и свободное место на компьютере.',
  backupInvalid: 'Копия повреждена или недоступна на этом компьютере.',
  noConfig: 'Пока нет доступной конфигурации. Проверь службу на роутере.',
  denied: 'Для восстановления включи нужные расширения и проверь их права.',
  protected: 'Копия меняет защиту действующих устройств. Текущие запреты сохранены.',
  pending: 'Дождись завершения пробного применения.',
  unchanged: 'Эти настройки уже действуют.',
  stale: 'Состояние изменилось. Обнови данные и проверь план ещё раз.',
  conflict: 'Обнаружен конфликт с текущими файлами или версиями служб.',
  serviceDown: 'Роутер не подтвердил соединение. Проверь состояние службы после отката.',
  space: 'Недостаточно места или доступной памяти на роутере.',
  busy: 'Дождись завершения текущего действия.',
  uncertain: 'Нет подтверждения результата. Подожди минуту и проверь состояние службы перед повтором.',
}
function date(kind: BackupKind) {
  return new Date(copies.value[kind]!).toLocaleString('ru-RU')
}
async function request(intent: BackupAction) {
  if (running.value || props.busy) return
  running.value = true
  loaded.value = true
  issue.value = ''
  note.value = ''
  try {
    const result = await props.manage(intent)
    if (result.error === 'cancelled') return
    const listing = schema.safeParse(result.copies)
    if (result.error || !listing.success) {
      issue.value =
        props.phone && result.error === 'backupStorage'
          ? 'Проверь место для копий на роутере.'
          : (errors[result.error ?? ''] ?? 'Проверь связь с роутером и доступность копий.')
      return
    }
    copies.value = listing.data
    if (intent.action === 'recover') {
      note.value = 'Настройки восстановлены. Роутер подтвердил работу службы.'
      emit(
        'restored',
        intent.copy === 'service' || intent.copy === 'previousService' ? 'service' : 'dns',
      )
    }
    if (intent.action === 'save')
      note.value = props.phone
        ? 'Зашифрованная копия сохранена на роутере.'
        : 'Зашифрованная копия сохранена и проверена на этом компьютере.'
    if (intent.action === 'delete') note.value = 'Локальная копия удалена.'
  } finally {
    running.value = false
  }
}
watch(
  () => props.busy,
  (busy) => {
    if (!busy && !loaded.value) void request({ action: 'status' })
  },
  { immediate: true },
)
</script>
<template>
  <section v-if="rows.length || issue" class="panel">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="headline flex items-center gap-2">
        <ArchiveRestore :size="20" class="text-brand" />Резервные копии
      </h2>
      <UButton
        size="sm"
        color="neutral"
        variant="ghost"
        :disabled="busy || running"
        @click="request({ action: 'status' })"
        >Обновить список</UButton
      >
    </div>
    <p v-if="phone" class="sub mt-3 max-w-3xl leading-5">
      Копии зашифрованы и хранятся на роутере. Копии с компьютера доступны отдельно.
    </p>
    <p v-else class="sub mt-3 max-w-3xl leading-5">
      Копии настроек OWHome зашифрованы на этом компьютере и привязаны к адресу, пользователю и ключу
      роутера. Перед удалением службы сохраняется отдельная автоматическая копия. Настройки провайдера и
      прошивка в неё не входят.
    </p>
    <div class="mt-4 grid gap-4 lg:grid-cols-2">
      <div v-for="r in rows" :key="r.key" class="rounded-xl bg-muted p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <strong class="text-sm">{{ r.label }}</strong>
          <UButton
            v-if="r.enabled"
            class="whitespace-nowrap"
            size="sm"
            variant="soft"
            :disabled="busy || running"
            @click="request({ action: 'save', copy: r.key })"
            ><Save :size="14" />Сохранить</UButton
          >
        </div>
        <p v-if="!r.items.length" class="sub mt-3">
          {{ phone ? 'На роутере пока нет копий.' : 'На этом компьютере пока нет копий.' }}
        </p>
        <p v-if="!r.enabled" class="sub mt-2">Для восстановления включи расширение.</p>
        <div
          v-for="k in r.items"
          :key="k"
          class="mt-3 flex flex-wrap items-center gap-2 border-t border-default pt-3"
        >
          <div class="min-w-32 grow">
            <b class="block text-xs">{{ k === r.key ? 'Ручная' : 'Автоматическая' }}</b><span
              class="sub"
              >{{ date(k) }}</span
            >
          </div>
          <UButton
            v-if="r.enabled"
            variant="soft"
            size="sm"
            :disabled="busy || running"
            @click="request({ action: 'recover', copy: k })"
            >Восстановить</UButton
          >
          <button
            class="icon-button hover:text-error"
            :disabled="busy || running"
            :aria-label="'Удалить копию · ' + r.label + ' · ' + date(k)"
            @click="request({ action: 'delete', copy: k })"
          >
            <Trash2 :size="16" />
          </button>
        </div>
      </div>
    </div>
    <p v-if="running" class="sub mt-3" role="status">Проверяем состояние…</p>
    <p v-else-if="issue" class="mt-3 text-sm text-warning" role="alert">{{ issue }}</p>
    <p v-else-if="note" class="mt-3 text-sm text-upload" role="status">{{ note }}</p>
  </section>
</template>
