<script setup lang="ts">
import { ref } from 'vue'
import { Check, Copy, FileJson, X } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import { snapshotSchema, type Snapshot } from '@/entities/router'

const emit = defineEmits<{ load: [snapshot: Snapshot] }>()
const dialog = ref<HTMLDialogElement>()
const error = ref('')
const copied = ref(false)
const source = ref<HTMLInputElement>()
const command = 'pnpm snapshot root@openwrt.lan'

defineExpose({
  open() {
    copied.value = false
    error.value = ''
    dialog.value?.showModal()
  },
})

async function copy() {
  try {
    await navigator.clipboard.writeText(command)
    copied.value = true
    error.value = ''
  } catch {
    error.value = 'Не удалось скопировать. Выдели команду вручную.'
  }
}

async function load(file?: File) {
  if (!file) return
  if (source.value) source.value.value = ''
  if (file.size > 512 * 1024) {
    error.value = 'Файл больше 512 КБ. Нужен снимок OWHome.'
    return
  }
  try {
    const data = snapshotSchema.parse(JSON.parse(await file.text()))
    emit('load', data)
    dialog.value?.close()
  } catch {
    error.value = 'Файл не подходит. Выбери JSON, созданный командой pnpm snapshot.'
  }
}
</script>

<template>
  <dialog
    ref="dialog"
    class="panel m-auto w-[min(94vw,520px)] text-default backdrop:bg-slate-950/45 backdrop:backdrop-blur-sm"
    aria-labelledby="modal-title"
  >
    <div class="flex items-center justify-between">
      <h2 id="modal-title" class="text-xl">Снимок роутера</h2>
      <button class="icon-button" aria-label="Закрыть" @click="dialog?.close()"><X :size="19" /></button>
    </div>
    <p class="mt-4 text-sm leading-6">
      В терминале из папки проекта выполни команду. Замени адрес на свой или укажи имя из конфигурации
      SSH.
    </p>
    <div class="my-3 flex items-center justify-between gap-2 rounded-xl bg-muted py-2 pr-2 pl-4">
      <code class="break-all text-sm">{{ command }}</code>
      <button
        class="icon-button"
        :aria-label="copied ? 'Скопировано' : 'Скопировать команду'"
        @click="copy"
      >
        <Check v-if="copied" :size="18" /><Copy v-else :size="18" />
      </button>
    </div>
    <p class="sub leading-5">
      При первом подключении сверь отпечаток ключа. Через 15 секунд терминал покажет путь к файлу в
      ~/OpenWrt-Home.
    </p>
    <div
      class="my-5 grid justify-items-center gap-3 rounded-2xl border border-dashed border-accented p-6 text-center hover:border-brand"
      @dragover.prevent
      @drop.prevent="load($event.dataTransfer?.files[0])"
    >
      <FileJson class="text-brand" :size="30" />
      <span class="text-sm">Перетащи сюда файл .snapshot.json</span>
      <input
        ref="source"
        type="file"
        accept=".json,application/json"
        hidden
        @change="load(source?.files?.[0])"
      />
      <UButton size="lg" @click="source?.click()">Выбрать файл</UButton>
    </div>
    <p v-if="error" role="alert" class="mb-3 text-sm text-error">{{ error }}</p>
    <p class="sub">
      Данные останутся в памяти вкладки до перезагрузки. Пароль роутера в браузере не нужен.
    </p>
  </dialog>
</template>
