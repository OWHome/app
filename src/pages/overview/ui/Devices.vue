<script setup lang="ts">
import { computed, ref } from 'vue'
import { Pencil, Wifi, Cable, Search } from '@lucide/vue'
import { aliases, deviceList, type Device, modes, type Mode } from '@/entities/router'

const props = defineProps<{
  devices: Device[]
  sources: string[]
  scope?: string
  assignments?: { mac: string; mode: Mode }[]
}>()
defineEmits<{ service: [] }>()
function mode(id: string) {
  return modes[props.assignments?.find((row) => row.mac === id)?.mode ?? 'direct']
}
const search = ref('')
const editing = ref('')
const draft = ref('')
const key = 'devices.' + props.scope
const names = ref<Record<string, string>>(props.scope ? aliases(props.scope) : {})
const presence = ref('all')
const filterMode = ref<Mode | ''>('')
const filtered = computed(() =>
  deviceList(props.devices, names.value, search.value).filter(
    (d) =>
      (presence.value === 'all' || d.online === (presence.value === 'online')) &&
      (!props.assignments ||
        !filterMode.value ||
        (props.assignments.find((row) => row.mac === d.id)?.mode ?? 'direct') === filterMode.value),
  ),
)
function edit(device: { id: string; name: string }) {
  editing.value = device.id
  draft.value = names.value[device.id] ?? device.name
}
function save() {
  if (draft.value.trim()) names.value[editing.value] = draft.value.trim()
  else delete names.value[editing.value]
  localStorage.setItem(key, JSON.stringify(names.value))
  editing.value = ''
}
function band(frequency: number) {
  return (frequency < 3000 ? '2,4' : frequency < 5925 ? '5' : '6') + ' ГГц'
}
</script>
<template>
  <section class="panel">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <h2 class="headline">
        Устройства <span class="sub ml-1">{{ filtered.length }}</span>
      </h2>
      <label class="relative"
        ><Search class="absolute top-3 left-3 text-muted" :size="16" /><input
          v-model="search"
          class="control pl-9"
          type="search"
          placeholder="Имя, IP или MAC"
          aria-label="Найти устройство"
      /></label>
    </div>
    <div v-if="scope" class="mb-2 flex flex-wrap items-center gap-2">
      <div class="segments flex-wrap">
        <button
          v-for="[value, label] in [
            ['all', 'Все'],
            ['online', 'В сети'],
            ['offline', 'Не в сети'],
          ]"
          :key="value"
          class="segment"
          :aria-pressed="presence === value"
          @click="presence = value"
        >
          {{ label }}
        </button>
      </div>
      <select
        v-if="assignments"
        v-model="filterMode"
        class="control w-auto py-1.5"
        aria-label="Режим устройства"
      >
        <option value="">Все режимы</option>
        <option v-for="(label, value) in modes" :key="value" :value="value">{{ label }}</option>
      </select>
    </div>
    <div class="divide-y divide-default">
      <div v-for="d in filtered" :key="d.id" class="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
        <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-muted text-brand"
          ><component :is="d.frequency ? Wifi : Cable" :size="19"
        /></span>
        <div class="min-w-0 flex-1 basis-44">
          <form v-if="editing === d.id" class="flex flex-wrap items-center gap-2" @submit.prevent="save">
            <input
              v-model="draft"
              class="control max-w-52"
              maxlength="64"
              aria-label="Имя устройства"
              placeholder="Имя устройства"
              @keydown.esc="editing = ''"
            />
            <button class="text-sm font-bold text-brand">Сохранить</button>
            <button type="button" class="sub" @click="editing = ''">Отмена</button>
          </form>
          <button
            v-else-if="scope"
            class="flex max-w-full items-center gap-2 font-bold text-highlighted"
            title="Переименовать устройство"
            @click="edit(d)"
          >
            <span class="truncate">{{ d.name }}</span><Pencil class="shrink-0 text-muted" :size="13" />
          </button>
          <strong v-else>{{ d.name }}</strong>
          <p v-if="scope" class="sub break-all">{{ d.ip || 'IP неизвестен' }} · {{ d.id }}</p>
        </div>
        <span class="sub"
          >{{
            d.frequency
              ? 'Wi-Fi · ' + band(d.frequency)
              : sources.includes('iw') && d.online
                ? 'LAN'
                : 'Тип не определён'
          }}{{ d.signal ? ' · ' + d.signal + ' дБм' : '' }}</span
        >
        <button
          v-if="assignments"
          class="rounded-lg bg-brand/10 px-2 py-1 text-xs font-bold text-brand hover:bg-brand/20"
          title="Открыть управление режимами"
          @click="$emit('service')"
        >
          {{ mode(d.id) }}
        </button>
        <span class="text-xs font-bold" :class="d.online ? 'text-upload' : 'text-muted'">{{
          d.online ? 'В сети' : 'Нет подтверждения'
        }}</span>
      </div>
    </div>
    <p v-if="!filtered.length" class="sub py-3">
      {{
        search || devices.length
          ? 'Ничего не найдено'
          : sources.length
            ? 'Клиентов пока не видно.'
            : 'Нет доступа к DHCP, таблице соседей или Wi-Fi.'
      }}
    </p>
    <p v-if="scope" class="sub mt-3 leading-5">
      Присутствие подтверждают Wi-Fi или таблица соседей. Имена сохраняются локально в этой панели. Новый
      частный MAC появится отдельной строкой.
    </p>
  </section>
</template>
