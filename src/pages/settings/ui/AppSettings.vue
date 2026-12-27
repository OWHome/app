<script setup lang="ts">
import { ChevronRight, FileUp, Moon, Router, Unplug } from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import USwitch from '@nuxt/ui/components/Switch.vue'

defineProps<{
  dark: boolean
  hidden: boolean
  router?: string
  phone: boolean
  busy: boolean
}>()
defineEmits<{ theme: []; snapshot: []; disconnect: []; router: []; logout: [] }>()
</script>

<template>
  <div class="grid min-w-0 gap-3.5">
    <section class="panel divide-y divide-default py-0 sm:py-0">
      <div class="flex items-center gap-3 py-4">
        <Moon class="shrink-0 text-brand" :size="19" />
        <label for="app-theme" class="headline grow cursor-pointer font-bold">Тёмная тема</label>
        <USwitch
          id="app-theme"
          :model-value="dark"
          aria-label="Тёмная тема"
          @update:model-value="$emit('theme')"
        />
      </div>
      <button
        v-if="!hidden"
        class="flex w-full items-center gap-3 py-4 text-left hover:text-brand disabled:opacity-50"
        :disabled="busy"
        @click="$emit('snapshot')"
      >
        <FileUp class="shrink-0 text-brand" :size="19" />
        <span class="min-w-0 grow">
          <span class="headline block font-bold">Открыть снимок</span>
          <span class="sub mt-0.5 block">Импорт из файла .snapshot.json</span>
        </span>
        <ChevronRight class="shrink-0 text-muted" :size="17" />
      </button>
    </section>
    <section v-if="!hidden" class="panel flex flex-wrap items-center gap-4">
      <button
        v-if="router"
        class="flex min-w-0 grow items-center gap-3 text-left hover:text-brand"
        @click="$emit('router')"
      >
        <Router class="shrink-0 text-brand" :size="19" />
        <span class="min-w-0">
          <span class="headline block wrap-anywhere font-bold">{{ router }}</span>
          <span class="sub mt-0.5 block">{{
            phone ? 'В домашней сети по HTTPS' : 'Локально по SSH'
          }}</span>
        </span>
        <ChevronRight class="shrink-0 text-muted" :size="17" />
      </button>
      <UButton color="neutral" variant="outline" :disabled="busy" @click="$emit('disconnect')">
        <Unplug :size="16" />{{ router ? 'Отключиться' : 'К подключению' }}
      </UButton>
    </section>
    <slot />
    <section
      v-if="phone && router && !hidden"
      class="panel flex flex-wrap items-center justify-between gap-3"
    >
      <div>
        <h2 class="headline">Доступ с телефона</h2>
        <p class="sub mt-1">Для повторной привязки понадобятся компьютер и новый код.</p>
      </div>
      <UButton color="error" variant="soft" :disabled="busy" @click="$emit('logout')"
        >Завершить сеанс</UButton
      >
    </section>
  </div>
</template>
