<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  Archive,
  CircleAlert,
  CircleCheck,
  CircleMinus,
  Clock3,
  LoaderCircle,
  Upload,
  X,
} from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import type { ArchiveImport } from '@/features/router-session'

const props = defineProps<{ batch: ArchiveImport; busy: boolean; phone?: boolean }>()
const picker = ref<HTMLInputElement>()
const section = ref<HTMLElement>()
const dragging = ref(false)
const done = computed(() => props.batch.rows.filter((row) => row.state === 'done').length)
const current = computed(() => props.batch.rows.find((row) => row.state === 'reading'))
const icons = {
  done: CircleCheck,
  error: CircleAlert,
  skipped: CircleMinus,
  waiting: Clock3,
  reading: LoaderCircle,
}
let target: string | undefined

function choose(id?: string) {
  if (!picker.value || props.busy) return
  target = id
  picker.value.multiple = !id
  picker.value.click()
}
defineExpose({ choose })

function start(files: File[], id?: string) {
  if (props.busy || !files.length) return
  void props.batch.start(files, id)
  section.value?.scrollIntoView({ block: 'nearest' })
}
function selected(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  input.multiple = true
  start(files, target)
  target = undefined
}
function over(event: DragEvent) {
  if (!event.dataTransfer?.types.includes('Files') || event.defaultPrevented) return
  event.preventDefault()
  const enabled = !props.busy && !document.querySelector('dialog[open]')
  event.dataTransfer.dropEffect = enabled ? 'copy' : 'none'
  dragging.value = enabled
}
function leave(event: DragEvent) {
  if (!event.relatedTarget) dragging.value = false
}
function drop(event: DragEvent) {
  dragging.value = false
  if (event.defaultPrevented || !event.dataTransfer?.files.length) return
  event.preventDefault()
  if (!document.querySelector('dialog[open]')) start(Array.from(event.dataTransfer.files))
}
onMounted(() => {
  window.addEventListener('dragover', over)
  window.addEventListener('dragleave', leave)
  window.addEventListener('drop', drop)
})
onBeforeUnmount(() => {
  window.removeEventListener('dragover', over)
  window.removeEventListener('dragleave', leave)
  window.removeEventListener('drop', drop)
  props.batch.stop()
})
</script>

<template>
  <section ref="section" class="panel min-w-0 scroll-mt-20" aria-label="Установка из файлов">
    <div class="flex flex-wrap items-center gap-3">
      <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-brand/10 text-brand">
        <Archive :size="21" />
      </span>
      <div class="min-w-0 flex-1 basis-44">
        <h2 class="headline">Установка из файлов</h2>
        <p class="sub mt-0.5">
          {{ phone ? 'Выбери один или несколько архивов' : 'Перетащи сюда один или несколько архивов' }}
          .owh или .zip до 384 КиБ каждый. Права подтверждаются отдельно.
        </p>
      </div>
      <input
        ref="picker"
        hidden
        multiple
        type="file"
        :accept="phone ? undefined : '.owh,.zip'"
        @change="selected"
      />
      <UButton
        v-if="batch.running"
        color="neutral"
        variant="outline"
        class="w-full justify-center sm:w-auto"
        :disabled="batch.stopping"
        @click="batch.stop()"
      >
        {{ batch.stopping ? 'Останавливаем…' : 'Остановить очередь' }}
      </UButton>
      <UButton v-else class="w-full justify-center sm:w-auto" :disabled="busy" @click="choose()">
        <Upload :size="16" />Выбрать архивы
      </UButton>
    </div>
    <p v-if="batch.issue" role="alert" class="sub mt-3 text-error">{{ batch.issue }}</p>
    <div v-if="batch.rows.length" class="mt-3 border-t border-default pt-2">
      <div class="flex items-center justify-between gap-2">
        <p class="min-w-0 text-sm font-bold wrap-anywhere" role="status">
          {{ batch.running ? 'Проверяем архивы' : 'Импорт завершён' }}
          · Успешно {{ done }} из {{ batch.rows.length }}
          <span v-if="current" class="sub"> · {{ current.name }}</span>
        </p>
        <button
          v-if="!batch.running"
          class="icon-button"
          aria-label="Скрыть результаты импорта"
          @click="batch.clear()"
        >
          <X :size="17" />
        </button>
      </div>
      <ul class="mt-1 max-h-64 divide-y divide-default overflow-auto">
        <li
          v-for="(row, index) in batch.rows"
          :key="index"
          class="flex items-start gap-2 py-2 text-sm text-muted"
          :class="{
            'text-success': row.state === 'done',
            'text-error': row.state === 'error',
            'text-brand': row.state === 'reading',
          }"
        >
          <component
            :is="icons[row.state]"
            :size="16"
            class="mt-0.5 shrink-0"
            :class="{ 'motion-safe:animate-spin': row.state === 'reading' }"
          />
          <div class="flex min-w-0 flex-1 flex-wrap justify-between gap-x-3 wrap-anywhere">
            <bdi class="font-semibold text-highlighted">{{ row.name }}</bdi>
            <span>{{ row.message }}</span>
          </div>
        </li>
      </ul>
    </div>
    <div
      v-if="dragging"
      class="pointer-events-none fixed inset-0 z-50 grid place-items-center bg-default/85 p-6 backdrop-blur-sm"
    >
      <div
        class="grid size-full place-content-center justify-items-center gap-3 rounded-2xl border-2 border-dashed border-brand text-brand"
      >
        <Upload :size="34" />
        <p class="text-center font-bold">Отпусти архивы для проверки</p>
      </div>
    </div>
  </section>
</template>
