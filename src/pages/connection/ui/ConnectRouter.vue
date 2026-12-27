<script setup lang="ts">
import { wailsHost } from '@/shared/lib/wails'
import { onMounted, reactive, ref } from 'vue'
import { ArrowRight, EyeOff, FileUp, Play, ShieldCheck } from '@lucide/vue'
import FieldHelp from './FieldHelp.vue'
import UButton from '@nuxt/ui/components/Button.vue'
import { nativeBridge, type Target } from '@/features/router-session'
import { ExtensionGuide } from '@/features/extension-guide'
import { BrandMark, RouterArt, Wordmark } from '@/shared/ui'

defineProps<{ busy: boolean; issue: string; warning: string }>()
const emit = defineEmits<{
  connect: [target: Target, replace: boolean]
  forget: [target: Target]
  demo: []
  snapshot: []
  hide: []
}>()
const bridge = nativeBridge()
const wails = !!wailsHost()
const linux = wails && navigator.userAgent.includes('Linux')
const target = reactive<Target>({ host: '', port: 22, user: 'root' })
const replace = ref(false)
const remembered = ref(false)
const confirm = ref<HTMLDialogElement>()
function forget() {
  confirm.value?.close()
  emit('forget', { ...target })
}
onMounted(async () => {
  const last = await bridge?.({ op: 'last' }).catch(() => undefined)
  if (last?.host && last.port && last.user && !target.host) {
    Object.assign(target, { host: last.host, port: last.port, user: last.user })
    remembered.value = true
  }
})
</script>
<template>
  <main
    class="mx-auto flex min-h-dvh max-w-[1050px] flex-col justify-center gap-6 px-6 pt-[max(2.5rem,env(safe-area-inset-top))] pb-[max(2.5rem,env(safe-area-inset-bottom))] sm:px-10"
  >
    <header class="flex items-center justify-between gap-4">
      <div class="flex items-center gap-2.5 text-xl font-extrabold tracking-tight text-highlighted">
        <BrandMark class="size-10" aria-hidden="true" /><Wordmark />
      </div>
      <div class="flex items-center gap-3">
        <button class="sub flex items-center gap-2 rounded-xl p-2 hover:bg-muted" @click="$emit('hide')">
          <EyeOff :size="17" />Скрыть данные
        </button>
        <slot />
      </div>
    </header>
    <div
      class="grid overflow-hidden rounded-[26px] border border-default bg-default shadow-sm md:grid-cols-[1fr_1.13fr]"
    >
      <section
        class="relative flex flex-col justify-between overflow-hidden bg-linear-to-br from-illustration via-canopy to-moss p-7 text-white lg:p-10"
      >
        <div>
          <h1 class="max-w-80 text-3xl leading-tight tracking-tight text-white lg:text-4xl">
            Твоя домашняя сеть
          </h1>
          <p class="mt-4 max-w-80 text-sm leading-6 text-white/80">
            Следи за скоростью, устройствами и Wi-Fi. Подключение напрямую к роутеру, без облака и
            аккаунта.
          </p>
        </div>
        <div class="my-4 hidden h-44 md:block"><RouterArt /></div>
        <p class="mt-6 flex items-start gap-3 text-sm leading-6 text-white/85">
          <ShieldCheck class="mt-0.5 shrink-0 text-glow" :size="20" />
          Сначала проверим ключ и прочитаем состояние OpenWrt. Настройки сети останутся без изменений.
        </p>
      </section>
      <section class="p-7 lg:p-10">
        <h2 class="mb-5 text-2xl tracking-tight">Подключить роутер</h2>
        <form v-if="bridge" class="space-y-4" @submit.prevent="$emit('connect', { ...target }, replace)">
          <div>
            <div class="flex items-center gap-1 text-sm font-bold">
              <label for="router-host">Адрес или имя роутера</label>
              <FieldHelp label="Где найти адрес роутера?">
                Подключись к Wi-Fi или кабелем к нужному роутеру.
                <template v-if="linux">
                  В Linux открой настройки активного подключения и найди шлюз IPv4.
                </template>
                <template v-else-if="wails">
                  В Windows открой «Параметры → Сеть и Интернет», выбери свойства подключения и найди
                  основной шлюз IPv4.
                </template>
                <template v-else>
                  На Mac открой «Системные настройки → Wi-Fi → Подробнее → TCP/IP» и скопируй значение
                  «Маршрутизатор».
                </template>
                Если в сети несколько роутеров, возьми LAN-адрес нужного OpenWrt в его веб-панели.
              </FieldHelp>
            </div>
            <input
              id="router-host"
              v-model.trim="target.host"
              :disabled="busy"
              class="control mt-2"
              placeholder="openwrt.lan"
              required
              maxlength="253"
              spellcheck="false"
              autocomplete="off"
            />
          </div>
          <details :open="target.port !== 22 || target.user !== 'root'">
            <summary class="sub cursor-pointer py-1 font-bold">Параметры SSH</summary>
            <div class="mt-2 grid grid-cols-[1fr_105px] gap-3">
              <div>
                <div class="sub flex items-center gap-1">
                  <label for="router-user">Пользователь</label>
                  <FieldHelp label="Как узнать пользователя SSH?">
                    В OpenWrt обычно используется root. Если вход по SSH настроен для другой учётной
                    записи, укажи её имя.
                  </FieldHelp>
                </div>
                <input
                  id="router-user"
                  v-model.trim="target.user"
                  :disabled="busy"
                  class="control mt-1"
                  required
                  maxlength="32"
                  autocomplete="off"
                />
              </div>
              <div>
                <div class="sub flex items-center gap-1">
                  <label for="router-port">Порт</label>
                  <FieldHelp label="Где найти порт SSH?">
                    Обычно 22. Если порт меняли, посмотри его в LuCI в разделе «Система →
                    Администрирование → Доступ по SSH».
                  </FieldHelp>
                </div>
                <input
                  id="router-port"
                  v-model.number="target.port"
                  :disabled="busy"
                  class="control mt-1"
                  type="number"
                  min="1"
                  max="65535"
                  required
                />
              </div>
            </div>
            <div class="mt-4 flex flex-wrap items-center justify-between gap-2">
              <label class="sub flex items-center gap-2"
                ><input v-model="replace" type="checkbox" :disabled="busy" />Ввести пароль заново</label
              >
              <button
                type="button"
                class="text-xs font-bold text-brand"
                :disabled="busy || !target.host"
                @click="confirm?.showModal()"
              >
                Забыть пароль
              </button>
            </div>
          </details>
          <p class="sub leading-5">
            При первом подключении сверь отпечаток ключа. Пароль вводится в отдельном системном окне.
          </p>
          <UButton
            type="submit"
            size="xl"
            class="w-full justify-center rounded-xl py-3 font-bold"
            :loading="busy"
            :disabled="busy"
          >
            {{ busy ? 'Проверяем подключение…' : remembered ? 'Подключиться снова' : 'Подключиться'
            }}<ArrowRight v-if="!busy" :size="18" />
          </UButton>
          <p v-if="issue" role="alert" class="text-sm text-error">{{ issue }}</p>
          <p v-if="warning" role="status" class="sub">{{ warning }}</p>
        </form>
        <p v-else class="sub leading-6">
          Подключение по SSH доступно в приложении для Mac, Windows и Linux. В браузере можно открыть
          снимок или изучить панель в деморежиме.
        </p>
        <div class="mt-6 flex flex-wrap gap-2 border-t border-default pt-5">
          <UButton
            variant="soft"
            class="grow justify-center whitespace-nowrap rounded-xl py-2.5"
            :disabled="busy"
            @click="$emit('demo')"
            ><Play :size="15" />Попробовать демо</UButton
          >
          <UButton
            color="neutral"
            variant="outline"
            class="grow justify-center whitespace-nowrap rounded-xl py-2.5"
            :disabled="busy"
            @click="$emit('snapshot')"
            ><FileUp :size="16" />Открыть снимок</UButton
          >
        </div>
      </section>
    </div>
    <div class="text-center"><ExtensionGuide /></div>
    <dialog ref="confirm" class="panel m-auto w-[min(94vw,400px)] text-default backdrop:bg-slate-950/45">
      <h2 class="headline">Забыть пароль на этом компьютере?</h2>
      <p class="sub my-4 break-all">
        {{ target.user }}@{{ target.host }} · {{ target.port }}. Доверенный ключ останется сохранённым.
      </p>
      <div class="flex justify-end gap-3">
        <UButton variant="soft" autofocus @click="confirm?.close()">Отмена</UButton>
        <UButton color="error" @click="forget">Забыть</UButton>
      </div>
    </dialog>
  </main>
</template>
