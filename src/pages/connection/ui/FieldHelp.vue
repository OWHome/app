<script setup lang="ts">
import { CircleHelp } from '@lucide/vue'
import UPopover from '@nuxt/ui/components/Popover.vue'

defineProps<{ label: string }>()
</script>

<template>
  <UPopover :content="{ align: 'start' }">
    <button
      type="button"
      :aria-label="label"
      class="grid size-8 shrink-0 place-items-center rounded-lg text-muted hover:bg-muted hover:text-highlighted"
    >
      <CircleHelp :size="16" />
    </button>
    <template #content>
      <p class="max-w-[min(18rem,calc(100vw-2rem))] p-3 text-sm leading-5 text-default">
        <slot />
      </p>
    </template>
  </UPopover>
</template>
