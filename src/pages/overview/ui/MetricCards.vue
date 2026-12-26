<script setup lang="ts">
import { computed } from 'vue'
import { contributions, type ExtensionView } from '@/entities/extension'
import { duration, type Snapshot } from '@/entities/router'
const props = defineProps<{ view: ExtensionView; data: Snapshot }>()
const cards = computed(() =>
  contributions(props.view).cards.filter((s) => s.id.split('.')[0] !== 'home'),
)
const available = computed(() => (100 * props.data.available) / props.data.memory)
function format(slot: string) {
  if (slot === 'card.memory') return Math.round(props.data.available / 1024) + ' МБ доступно'
  if (slot === 'card.cpu')
    return props.data.cpu == null ? 'CPU недоступен' : 'CPU · ' + props.data.cpu + '%'
  return duration(props.data.uptime)
}
</script>
<template>
  <div v-if="cards.length" class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
    <section v-for="card in cards" :key="card.id + card.slot" class="panel min-w-0">
      <p class="sub break-all">{{ card.id }}</p>
      <h2 class="headline mt-1 wrap-anywhere">{{ card.plugin.manifest.name }}</h2>
      <p class="mt-3 font-bold">{{ format(card.slot) }}</p>
      <p
        v-if="
          card.plugin.manifest.contributes.includes('check.memory') &&
          available < (card.plugin.threshold ?? 10)
        "
        class="mt-2 text-sm text-warning"
      >
        Свободной памяти меньше {{ card.plugin.threshold ?? 10 }}%
      </p>
    </section>
  </div>
</template>
