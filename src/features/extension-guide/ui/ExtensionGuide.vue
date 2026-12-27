<script setup lang="ts">
import { windowsHost } from '@/shared/lib/windows'
import { ref } from 'vue'
import { BookOpen, Download, X, FileJson, Terminal, FileText } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import example from '../../../../examples/resources/manifest.json?raw'
import pack from '../../../../examples/resources/pack.mjs?raw'
import guide from '../../../../docs/extension-agent.md?raw'
const dialog = ref<HTMLDialogElement>()
const error = ref('')
const files = {
  agent: {
    name: 'OWHome-AGENTS.md',
    body:
      guide +
      '\n## manifest.json\n\n```json\n' +
      example +
      '\n```\n\n## pack.mjs\n\n```js\n' +
      pack +
      '\n```\n',
  },
  example: { name: 'manifest.json', body: example },
  pack: { name: 'pack.mjs', body: pack },
}
async function save(kind: keyof typeof files) {
  error.value = ''
  const file = files[kind]
  try {
    const bridge = (
      window as Window & {
        webkit?: {
          messageHandlers?: {
            router?: { postMessage: (command: unknown) => Promise<{ error?: string }> }
          }
        }
      }
    ).webkit?.messageHandlers?.router
    const host = windowsHost()
    if (host || bridge) {
      const command = { op: 'guide', kind }
      const response = host
        ? await host.Send(JSON.stringify(command))
        : await bridge!.postMessage(command)
      if (response.error && response.error !== 'cancelled') throw Error()
    } else {
      const url = URL.createObjectURL(new Blob([file.body], { type: 'application/octet-stream' }))
      const link = document.createElement('a')
      link.href = url
      link.download = file.name
      link.click()
      setTimeout(() => URL.revokeObjectURL(url), 5000)
    }
  } catch {
    error.value = 'Не удалось сохранить файл. Выбери другую папку.'
  }
}
</script>
<template>
  <UButton color="neutral" variant="ghost" @click="dialog?.showModal()"
    ><BookOpen :size="17" />Как создать расширение</UButton
  >
  <dialog
    ref="dialog"
    class="panel m-auto max-h-[88dvh] w-[min(94vw,680px)] overflow-y-auto text-default backdrop:bg-slate-950/50"
    aria-labelledby="guide-title"
  >
    <div class="mb-5 flex items-center justify-between gap-3">
      <div>
        <p class="mb-1 text-xs font-bold text-brand">OPENWRT HOME · SDK 1</p>
        <h2 id="guide-title" class="text-xl">Как создать расширение</h2>
      </div>
      <button class="icon-button shrink-0" aria-label="Закрыть инструкцию" @click="dialog?.close()">
        <X :size="20" />
      </button>
    </div>
    <div class="space-y-5 text-sm leading-6">
      <div class="space-y-2 rounded-2xl bg-brand/10 p-4">
        <h3 class="font-bold">Задание для AI-агента</h3>
        <p>
          Передай агенту Markdown с контрактом SDK, примером, скриптом сборки и проверками. В файле нет
          данных твоей сети.
        </p>
        <UButton @click="save('agent')"><Download :size="16" />Сохранить инструкцию .md</UButton>
      </div>
      <p v-if="error" role="alert" class="text-error">{{ error }}</p>
      <section class="space-y-2">
        <h3 class="headline">1. Опиши модуль</h3>
        <p>
          В примере «Ресурсы роутера» три карточки и настраиваемый порог свободной памяти. Сохрани оба
          файла в одну папку. Для своего модуля измени издателя и идентификатор.
        </p>
        <div class="flex flex-wrap gap-2">
          <UButton variant="soft" @click="save('example')"><FileJson :size="16" />manifest.json</UButton
          ><UButton variant="soft" @click="save('pack')"><Terminal :size="16" />pack.mjs</UButton>
        </div>
        <details>
          <summary class="cursor-pointer font-bold text-brand">Пример манифеста</summary>
          <pre class="my-2 overflow-auto rounded-xl bg-muted p-3 text-xs">{{ example }}</pre>
        </details>
        <p>
          Укажи слоты карточек в <code>contributes</code>. Для метрик требуется
          <code>metrics.read</code>, для порога — <code>storage.private</code>. Сторонние модули работают
          по описанию, без доступа к SSH и запуска своего кода.
        </p>
      </section>
      <section class="space-y-2">
        <h3 class="headline">2. Подпиши пакет</h3>
        <p>
          В папке примера выполни команды с Node.js 24+. Ключ создаётся один раз. Храни его вне
          репозитория и используй для следующих версий.
        </p>
        <pre class="overflow-auto rounded-xl bg-muted p-3 text-xs">
node pack.mjs keygen "$HOME/owh-publisher.pem"
node pack.mjs pack "$HOME/owh-publisher.pem" resources.owh</pre>
      </section>
      <section class="space-y-2">
        <h3 class="headline">3. Установи и проверь</h3>
        <p>
          На тестовом подключении открой «Расширения → Выбрать архивы». Сверь отпечаток ключа и права. В
          «Обзоре» появятся карточки, а в «Установленные» можно изменить порог.
        </p>
        <p>
          Для обновления увеличь версию и подпиши пакет тем же ключом. Установи архив или приложи один
          .owh к стабильному выпуску на GitHub и укажи ссылку на публичный репозиторий в разделе «Другие
          источники».
        </p>
      </section>
      <UButton variant="outline" @click="save('agent')"
        ><FileText :size="16" />Сохранить полное руководство</UButton
      >
    </div>
  </dialog>
</template>
