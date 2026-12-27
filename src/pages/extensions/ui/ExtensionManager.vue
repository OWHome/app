<script setup lang="ts">
import { ExtensionGuide } from '@/features/extension-guide'
import { computed, ref } from 'vue'
import ArchiveImport from './ArchiveImport.vue'
import type { ArchiveImport as ArchiveBatch } from '@/features/router-session'
import { Box, Download, PackageCheck, RotateCcw, Trash2 } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import {
  extensionMessage,
  type ExtensionView,
  type ExtensionAction,
  type ExtensionItem,
} from '@/entities/extension'
import type { PluginEvent } from '@openwrt-home/sdk'
const props = defineProps<{
  view: ExtensionView
  archives: ArchiveBatch
  busy: boolean
  events: PluginEvent[]
  phone?: boolean
}>()
defineEmits<{ manage: [action: ExtensionAction] }>()
const archiveInput = ref<InstanceType<typeof ArchiveImport>>()
const tabs = ['Каталог', 'Установленные', 'Обновления'] as const
const tab = ref<(typeof tabs)[number]>('Каталог')
const repository = ref('')
const installed = computed(() => new Map(props.view.installed.map((item) => [item.manifest.id, item])))
const rows = computed(() => {
  if (tab.value === 'Установленные') return props.view.installed
  if (tab.value === 'Обновления')
    return props.view.catalog.filter(({ manifest: m }) => {
      const current = installed.value.get(m.id)
      return !!current && current.manifest.publisher === 'home'
    })
  return props.view.catalog
})
function limits(row: ExtensionItem) {
  const m = row.manifest
  return [
    m.permissions.some(
      (p) =>
        p === 'service.manage' ||
        p === 'policy.route' ||
        p === 'mobile.manage' ||
        p === 'notifications.telegram',
    )
      ? 'OpenWrt 25.12.7 · ARM64'
      : 'OpenWrt ' + m.router.minimum + '+',
    ...m.router.services,
    ...m.dependencies.map((d) => d.id + ' ' + d.minimum + '+'),
  ].join(' · ')
}
function newer(m: ExtensionItem['manifest']) {
  const old = installed.value.get(m.id)
  return (
    old &&
    (old.packageRequired || m.version.localeCompare(old.manifest.version, 'en', { numeric: true }) > 0)
  )
}
const activity = computed(() => {
  const event = props.events.at(-1)
  if (!event) return ''
  const verbs = {
    activate: 'включено',
    deactivate: 'отключено',
    install: 'установлено',
    uninstall: 'удалено',
    update: 'обновлено',
  }
  return event.id + ' · ' + verbs[event.type]
})
</script>
<template>
  <div class="grid min-w-0 items-start gap-3.5 xl:grid-cols-[minmax(0,1fr)_300px]">
    <ArchiveImport
      ref="archiveInput"
      class="xl:col-span-2"
      :batch="archives"
      :busy="busy"
      :phone="phone"
    />
    <section class="panel">
      <div class="segments mb-4 flex-wrap">
        <button
          v-for="name in tabs"
          :key="name"
          class="segment px-3"
          :aria-pressed="name === tab"
          @click="tab = name"
        >
          {{ name }}
        </button>
      </div>
      <p v-if="tab === 'Обновления'" class="sub mb-4">
        Проверь обновления на GitHub или выбери подписанный файл с новой версией. Предыдущий пакет
        останется для отката.
      </p>
      <p v-if="activity" class="sub mb-2" role="status">{{ activity }}</p>
      <p v-if="!rows.length" class="sub py-6">
        {{
          tab === 'Обновления'
            ? 'Нет официальных модулей для проверки. Для стороннего расширения выбери новый архив или ссылку на репозиторий.'
            : 'Расширений пока нет. Все основные показатели доступны без установки.'
        }}
      </p>
      <article
        v-for="row in rows"
        :key="row.manifest.id"
        class="flex items-start gap-4 border-t border-default py-5 last:pb-0"
      >
        <div
          class="hidden size-11 shrink-0 place-items-center rounded-xl bg-brand/10 text-brand sm:grid"
        >
          <PackageCheck v-if="installed.has(row.manifest.id)" :size="23" /><Box v-else :size="23" />
        </div>
        <div class="min-w-0 grow">
          <h2 class="flex flex-wrap items-baseline gap-2 text-base break-words">
            {{ row.manifest.name }}
            <span v-if="tab === 'Установленные' || row.checked" class="sub">{{
              row.manifest.version
            }}</span>
          </h2>
          <p class="sub mt-1 break-all">
            {{ row.manifest.id }} ·
            {{ row.manifest.publisher === 'home' ? 'OWHome' : 'Сторонний издатель' }}
          </p>
          <p class="my-3 text-sm leading-6 wrap-anywhere">{{ row.manifest.description }}</p>
          <p class="sub">{{ limits(row) }}</p>
          <p v-if="row.repository" class="sub mt-1 wrap-anywhere">
            {{ row.repository.replace('https://', '') }}
          </p>
          <p v-if="row.reason" class="sub mt-2 text-warning">{{ extensionMessage(row.reason) }}</p>
          <div class="mt-4 flex flex-wrap items-center gap-2">
            <template v-if="tab === 'Обновления'">
              <span class="sub"
                >Установлено · {{ installed.get(row.manifest.id)?.manifest.version }}</span
              >
              <UButton
                v-if="row.repository"
                variant="soft"
                :disabled="busy"
                @click="$emit('manage', { action: 'check', id: row.manifest.id })"
                >Проверить GitHub</UButton
              >
              <span v-if="row.checked && !newer(row.manifest)" class="sub text-upload"
                >Новых версий нет</span
              >
              <UButton
                v-if="row.repository && row.checked && newer(row.manifest)"
                :disabled="busy || !!row.reason"
                @click="$emit('manage', { action: 'install', id: row.manifest.id })"
                >Обновить с GitHub</UButton
              >
              <UButton variant="outline" :disabled="busy" @click="archiveInput?.choose(row.manifest.id)"
                >Из файла</UButton
              >
            </template>
            <template v-else-if="tab === 'Установленные'">
              <UButton
                variant="soft"
                :disabled="
                  busy || (!!row.reason && !row.enabled) || (phone && row.manifest.id === 'home.mobile')
                "
                @click="
                  $emit('manage', { action: row.enabled ? 'disable' : 'enable', id: row.manifest.id })
                "
                >{{ row.enabled ? 'Отключить' : 'Включить' }}</UButton
              >
              <UButton
                v-if="row.previous && !(phone && row.manifest.id === 'home.mobile')"
                color="neutral"
                variant="outline"
                :disabled="busy"
                @click="$emit('manage', { action: 'rollback', id: row.manifest.id })"
                ><RotateCcw :size="15" />Вернуть {{ row.previous }}</UButton
              >
              <UButton
                v-if="row.packageRequired || row.manifest.publisher !== 'home'"
                color="neutral"
                variant="outline"
                :disabled="busy"
                @click="archiveInput?.choose(row.manifest.id)"
                >Обновить из файла</UButton
              >
              <UButton
                variant="ghost"
                color="error"
                :disabled="busy || (phone && row.manifest.id === 'home.mobile')"
                @click="$emit('manage', { action: 'remove', id: row.manifest.id })"
                ><Trash2 :size="15" />Удалить</UButton
              >
            </template>
            <button
              v-else-if="installed.has(row.manifest.id) && tab === 'Каталог'"
              class="text-sm font-bold text-brand"
              @click="tab = 'Установленные'"
            >
              Установлено · Управление
            </button>
            <template v-else-if="!row.reason">
              <UButton
                :disabled="busy"
                @click="$emit('manage', { action: 'install', id: row.manifest.id })"
                ><Download :size="15" />Установить с GitHub</UButton
              >
              <UButton variant="outline" :disabled="busy" @click="archiveInput?.choose(row.manifest.id)"
                >Из файла</UButton
              >
            </template>
          </div>
          <label
            v-if="
              tab === 'Установленные' &&
              row.active &&
              row.manifest.contributes.includes('settings.threshold')
            "
            class="sub mt-3 flex items-center gap-2"
            >Предупреждать, если доступно менее
            <input
              class="control w-20"
              type="number"
              min="1"
              max="95"
              :value="row.threshold ?? 10"
              :disabled="busy"
              @change="
                $emit('manage', {
                  action: 'threshold',
                  id: row.manifest.id,
                  threshold: ($event.target as HTMLInputElement).valueAsNumber,
                })
              "
            />
            % памяти
          </label>
        </div>
      </article>
    </section>
    <aside class="panel space-y-4">
      <ExtensionGuide />
      <h2 class="headline">Установка с GitHub</h2>
      <p class="sub leading-5">
        Укажи публичный репозиторий. Перед установкой сверь отпечаток ключа издателя.
      </p>
      <form
        class="space-y-3 border-t border-default pt-4"
        @submit.prevent="$emit('manage', { action: 'github', repository })"
      >
        <label class="sub"
          >GitHub Releases<input
            v-model.trim="repository"
            class="control mt-2"
            type="url"
            autocomplete="off"
            placeholder="https://github.com/…"
            maxlength="180"
            required
        /></label>
        <UButton
          type="submit"
          class="w-full justify-center"
          variant="outline"
          :disabled="busy || !repository"
          >Проверить выпуск</UButton
        >
      </form>
      <p class="sub leading-5">
        {{
          phone
            ? 'Каталог и разрешения телефона хранятся на роутере отдельно от настроек компьютера.'
            : 'Расширения хранятся на компьютере отдельно для каждого подключения.'
        }}
        При отключении или удалении расширения настройки службы сохраняются.
      </p>
    </aside>
  </div>
</template>
