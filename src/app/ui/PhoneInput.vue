<script setup lang="ts">
import { ref } from 'vue'
import UButton from '@nuxt/ui/components/Button.vue'
import type { PhoneInput, PhoneInputKind } from '@/features/router-session'

const dialog = ref<HTMLDialogElement>()
const kind = ref<PhoneInputKind>('key')
const code = ref('')
const input = ref('')
const refresh = ref(false)
const issue = ref('')
const file = ref<File>()
const fileInput = ref<HTMLInputElement>()
let resolve: ((result: PhoneInput | undefined) => void) | undefined
const titles = {
  key: 'Добавить профиль',
  file: 'Добавить профили из файла',
  subscription: 'Открыть HTTPS-подписку',
  telegram: 'Привязать Telegram-бота',
}
function clear() {
  input.value = ''
  file.value = undefined
  if (fileInput.value) fileInput.value.value = ''
  code.value = ''
  refresh.value = false
  issue.value = ''
}
function end(result?: PhoneInput) {
  const done = resolve
  resolve = undefined
  if (dialog.value?.open) dialog.value.close()
  clear()
  done?.(result)
}

defineExpose({
  open(mode: PhoneInputKind, pairingCode = '') {
    if (!dialog.value || resolve) return Promise.resolve(undefined)
    clear()
    kind.value = mode
    code.value = pairingCode
    dialog.value.showModal()
    return new Promise<PhoneInput | undefined>((done) => {
      resolve = done
    })
  },
})

async function submit() {
  const selected = file.value
  let text = input.value.trim()
  if (kind.value === 'file') {
    const limit = 512
    if (!selected || selected.size < 1 || selected.size > limit * 1024) {
      issue.value = 'Выбери файл размером до ' + limit + ' КиБ.'
      return
    }
    try {
      text = await selected.text()
    } catch {
      issue.value = 'Не удалось прочитать файл.'
      return
    }
  }
  if (kind.value === 'subscription') {
    try {
      const url = new URL(text)
      if (url.protocol !== 'https:' || url.username || url.password) throw new Error()
      if (!window.confirm('Роутер загрузит подписку с ' + url.hostname + '. Продолжить?')) {
        end()
        return
      }
    } catch {
      issue.value = 'Введи ссылку HTTPS.'
      return
    }
  }
  if (kind.value === 'telegram' && !/^\d{5,14}:[A-Za-z0-9_-]{30,100}$/.test(text)) {
    issue.value = 'Проверь токен отдельного бота из @BotFather.'
    return
  }
  if (!text) {
    issue.value = 'Добавь данные для продолжения.'
    return
  }
  end({ text, refresh: refresh.value })
}
</script>

<template>
  <dialog
    ref="dialog"
    class="panel m-auto w-[min(94vw,480px)] text-default backdrop:bg-slate-950/45"
    @close="end()"
  >
    <form class="grid gap-4" @submit.prevent="submit">
      <h2 class="headline">{{ titles[kind] }}</h2>
      <p v-if="kind === 'telegram'" class="sub">
        В течение пяти минут отправь команду личному боту. Затем введи его токен.
      </p>
      <code
        v-if="kind === 'telegram'"
        class="select-all rounded-xl bg-elevated p-3 text-xs wrap-anywhere"
        >/start {{ code }}</code
      >
      <label v-if="kind === 'file'" class="grid gap-2 text-sm">
        Текстовый файл
        <input
          ref="fileInput"
          type="file"
          class="control"
          accept=".txt,.conf,text/plain"
          @change="file = ($event.target as HTMLInputElement).files?.[0]"
        />
      </label>
      <label v-else class="grid gap-2 text-sm">
        {{
          kind === 'telegram'
            ? 'Токен бота'
            : kind === 'subscription'
              ? 'Ссылка подписки'
              : 'Ключ подключения'
        }}
        <input
          v-model="input"
          type="password"
          maxlength="4096"
          autocomplete="off"
          autocapitalize="off"
          :spellcheck="false"
          class="control"
        />
      </label>
      <label v-if="kind === 'subscription'" class="flex items-center gap-2 text-sm">
        <input v-model="refresh" type="checkbox" />Заменить профили по названию
      </label>
      <p v-if="issue" role="alert" class="sub text-error">{{ issue }}</p>
      <div class="flex justify-end gap-2">
        <UButton type="button" variant="soft" color="neutral" @click="end()">Отмена</UButton>
        <UButton type="submit">Проверить</UButton>
      </div>
    </form>
  </dialog>
</template>
