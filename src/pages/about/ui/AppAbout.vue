<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { ArrowUpRight, FolderGit2, Globe, RefreshCw, UserRound } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import USwitch from '@nuxt/ui/components/Switch.vue'
import { BrandMark, Wordmark } from '@/shared/ui'
import { version } from '../../../../package.json'
import urls from '../links.json'

const links = [
  { title: 'Автор на GitHub', icon: UserRound, url: urls.author },
  { title: 'Проект на GitHub', icon: FolderGit2, url: urls.project },
  { title: 'Сайт OWHome', icon: Globe, url: urls.site },
]
type UpdateAction = 'status' | 'enable' | 'disable' | 'check'
type UpdateState = { automatic: boolean; checking: boolean }
type UpdateHandler = { postMessage(action: UpdateAction): Promise<UpdateState> }
const updates = (window as Window & { webkit?: { messageHandlers?: { updates?: UpdateHandler } } })
  .webkit?.messageHandlers?.updates
const state = ref<UpdateState>()
const error = ref(false)

async function request(action: UpdateAction) {
  if (!updates) return
  try {
    state.value = await updates.postMessage(action)
    error.value = false
  } catch {
    error.value = true
  }
}
function refresh() {
  void request('status')
}
onMounted(() => {
  window.addEventListener('updates-changed', refresh)
  refresh()
})
onUnmounted(() => window.removeEventListener('updates-changed', refresh))
</script>

<template>
  <div class="grid min-w-0 gap-3.5">
    <section class="panel divide-y divide-default py-0 sm:py-0">
      <div class="flex flex-wrap items-center gap-4 py-5">
        <BrandMark class="size-14" aria-hidden="true" />
        <div class="mr-auto">
          <h2 class="text-xl"><Wordmark /></h2>
          <p class="sub mt-0.5">Версия {{ version }}</p>
        </div>
        <UButton v-if="updates" variant="soft" :loading="state?.checking" @click="request('check')">
          <RefreshCw v-if="!state?.checking" :size="16" />
          {{ state?.checking ? 'Проверяем обновления…' : 'Проверить обновления' }}
        </UButton>
      </div>
      <div v-if="updates" class="flex items-center gap-3 py-4">
        <div class="grow">
          <label for="app-updates" class="headline cursor-pointer font-bold">
            Проверять обновления автоматически
          </label>
          <p id="updates-hint" class="sub mt-1">
            OWHome проверяет GitHub раз в сутки. Скачивание начнётся только после подтверждения.
          </p>
        </div>
        <USwitch
          id="app-updates"
          aria-describedby="updates-hint"
          :disabled="!state"
          :model-value="state?.automatic ?? false"
          @update:model-value="request($event ? 'enable' : 'disable')"
        />
      </div>
      <p v-else class="sub py-4">Новые версии доступны на странице проекта на GitHub.</p>
      <p v-if="error" role="alert" class="py-4 text-sm text-error">
        Не удалось получить настройки обновлений. Попробуй ещё раз.
      </p>
    </section>
    <section aria-label="Ссылки" class="panel divide-y divide-default py-0 sm:py-0">
      <a
        v-for="link in links"
        :key="link.url"
        :href="link.url"
        target="_blank"
        rel="noopener noreferrer"
        class="flex items-center gap-3 py-4 hover:text-brand"
      >
        <component :is="link.icon" :size="19" class="shrink-0 text-brand" />
        <span class="min-w-0 grow">
          <span class="headline block font-bold">{{ link.title }}</span>
          <span class="sub mt-0.5 block wrap-anywhere">{{ link.url.replace(/^https?:\/\//, '') }}</span>
        </span>
        <ArrowUpRight :size="17" class="shrink-0 text-muted" />
      </a>
    </section>
  </div>
</template>
