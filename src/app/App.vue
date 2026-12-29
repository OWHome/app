<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import {
  Activity,
  ChartNoAxesCombined,
  ChevronRight,
  MonitorSmartphone,
  Router,
  House,
  Info,
  ShieldAlert,
  CircleCheck,
  Link,
  Send,
  Smartphone,
  EyeOff,
  Eye,
  Globe,
  Route,
  SlidersHorizontal,
  Menu,
  Moon,
  Pause,
  Play,
  Settings,
  Blocks,
  Sun,
} from '@lucide/vue'
import UButton from '@nuxt/ui/components/Button.vue'
import UDropdownMenu, { type DropdownMenuItem } from '@nuxt/ui/components/DropdownMenu.vue'
import {
  useDemoDashboard,
  volume,
  demoStations,
  demo,
  duration,
  time,
  type Snapshot,
  aliases,
  deviceList,
} from '@/entities/router'
import {
  OverviewHeader,
  NetworkPulse,
  ConnectionDiagnostics,
  Diagnostics,
  TrafficMeter,
  DeviceTraffic,
  TrafficChart,
  Resources,
  Radios,
  Devices,
  MetricCards,
} from '@/pages/overview'
import {
  useDiagnosis,
  type Bridge,
  createSources,
  nativeBridge,
  activePhonePanel,
  phoneBridge,
  phoneLogout,
  useService,
  panelAdapter,
} from '@/features/router-session'
import ImportDialog from './ui/ImportDialog.vue'
import { BrandMark, RouterArt, PanelRenderer, Wordmark } from '@/shared/ui'
import PhoneInput from './ui/PhoneInput.vue'
import { ConnectRouter } from '@/pages/connection'
import { AppAbout } from '@/pages/about'
import { AppSettings, SettingsBackups } from '@/pages/settings'
import { ExtensionManager } from '@/pages/extensions'
import { contributions } from '@/entities/extension'

const { preview } = defineProps<{ preview?: Bridge }>()
const onPhone = !preview && activePhonePanel()
const phoneInput = ref<InstanceType<typeof PhoneInput>>()
const sources = createSources(
  onPhone
    ? phoneBridge((kind, code) => phoneInput.value?.open(kind, code) ?? Promise.resolve(undefined))
    : (preview ?? nativeBridge()),
  !preview && localStorage.getItem('presentation') === 'yes',
)
const { hidden, source: current, busy, issue, warning, extensions, extensionIssue, events } = sources
const live = computed(() => (current.value.kind === 'live' ? current.value : undefined))
const system = computed(() => live.value?.data.system)
const online = computed(() =>
  live.value && live.value.data.system.sources.some((s) => s === 'neighbor' || s === 'iw')
    ? live.value.data.devices.filter((d) => d.online).length
    : undefined,
)
const confirmReveal = ref<HTMLDialogElement>()
function present() {
  if (hidden.value) {
    confirmReveal.value?.showModal()
    return
  }
  switchMode(true)
}
function switchMode(mask: boolean) {
  confirmReveal.value?.close()
  sources.present(mask)
  if (tab.value !== 'Подключения' || !mask) tab.value = 'Обзор'
  paused.value = false
  localStorage.setItem('presentation', mask ? 'yes' : 'no')
  window.scrollTo({ top: 0 })
  if (!mask && onPhone) void sources.resume()
}
const tabs = [
  { name: 'Обзор', icon: House, group: 'Сеть' },
  { name: 'Устройства', icon: MonitorSmartphone, group: 'Сеть' },
  { name: 'Трафик', icon: ChartNoAxesCombined, group: 'Сеть' },
  { name: 'service', icon: Globe, group: 'Управление' },
  { name: 'Маршруты', icon: Route, group: 'Управление' },
  { name: 'Фильтры', icon: SlidersHorizontal, group: 'Управление' },
  { name: 'Диагностика', icon: Activity, group: 'Система' },
  { name: 'Роутер', icon: Router, group: 'Система' },
  { name: 'Расширения', icon: Blocks, group: 'Система' },
  { name: 'Подключения', icon: Link, group: '' },
  { name: 'Настройки', icon: Settings, group: '' },
  { name: 'О приложении', icon: Info, group: '' },
] as const
const connections = ['Telegram', 'iPhone'] as const
const connection = ref<(typeof connections)[number]>('Telegram')
const radioView = ref(false)
const tab = ref<(typeof tabs)[number]['name']>('Обзор')
const dark = ref(
  preview
    ? matchMedia('(prefers-color-scheme: dark)').matches
    : localStorage.getItem('theme') === 'dark',
)
const source = ref<InstanceType<typeof ImportDialog>>()
const isDemo = computed(() => current.value.kind === 'demo')
const slots = computed(() => contributions(extensions.value))
const provider = computed(() => slots.value.provider('menu.service'))
const routes = computed(() =>
  provider.value?.contributes.includes('menu.routes')
    ? provider.value
    : slots.value.provider('menu.routes'),
)
const tabLabel = (name: typeof tab.value) =>
  name === 'service' ? (provider.value?.name ?? 'Служба') : name
const serviceScope = computed(() =>
  provider.value && live.value
    ? live.value.scope + ':' + provider.value.id + '@' + provider.value.version
    : undefined,
)
const service = useService(sources.service, serviceScope)
const {
  state: serviceState,
  label: serviceLabel,
  action: serviceAction,
  issue: serviceIssue,
  note: serviceNote,
  uncertain: serviceUncertain,
} = service
const panel = panelAdapter(sources, service)
const serviceDevices = computed(() =>
  live.value ? deviceList(live.value.data.devices, aliases(live.value.scope), '') : [],
)
const routeRows = computed(() => {
  const assigned = serviceState.value?.devices ?? []
  const rows = serviceDevices.value.map((d) => ({
    id: d.id,
    name: d.name,
    mode: assigned.find((a) => a.mac === d.id)?.mode ?? 'direct',
  }))
  for (const a of assigned)
    if (!rows.some((d) => d.id === a.mac))
      rows.push({ id: a.mac, name: 'Устройство · ' + a.mac.slice(-5), mode: a.mode })
  return rows
})
async function restored(kind: 'dns' | 'service') {
  if (kind === 'service' && serviceScope.value) await service.request({ action: 'status' })
  await sources.refresh()
}
const diagnosis = useDiagnosis(
  computed(() => {
    const s = live.value
    if (!s || issue.value) return
    const v = serviceScope.value && serviceState.value
    return {
      scope: s.scope,
      at: s.data.snapshot.at,
      wan: s.data.snapshot.wan,
      service: v && v.enabled && !serviceUncertain.value && !v.reason ? v.connected : null,
    }
  }),
  sources.diagnose,
)
const visibleTabs = computed(() =>
  tabs.filter((t) => {
    if (preview) return ['Обзор', 'Устройства', 'Трафик', 'Диагностика', 'Роутер'].includes(t.name)
    return t.name === 'Расширения'
      ? !!live.value
      : t.name === 'Обзор' ||
          t.name === 'Роутер' ||
          t.name === 'Диагностика' ||
          t.name === 'Трафик' ||
          (t.name === 'Устройства' && (!!live.value || isDemo.value)) ||
          (t.name === 'Подключения' && (!!live.value || hidden.value)) ||
          t.name === 'Настройки' ||
          t.name === 'О приложении' ||
          (t.name === 'service' && !!serviceScope.value) ||
          (t.name === 'Маршруты' && !!serviceScope.value && !!routes.value) ||
          (t.name === 'Фильтры' && !!live.value && slots.value.has('menu.adblock'))
  }),
)
const mobileTabs = computed(() =>
  visibleTabs.value.filter(({ name }) => ['Обзор', 'Устройства', 'Трафик', 'service'].includes(name)),
)
const groups = computed(() =>
  ['Сеть', 'Управление', 'Система', '']
    .map((label) => ({
      label,
      items: visibleTabs.value.filter((item) => item.group === label),
    }))
    .filter((group) => group.items.length),
)
function navigate(name: typeof tab.value | 'wifi') {
  radioView.value = name === 'wifi' || (name === 'Диагностика' && current.value.kind === 'snapshot')
  tab.value = name === 'wifi' ? 'Диагностика' : name
}
const mobileActions = computed<DropdownMenuItem[]>(() => [
  {
    label: hidden.value ? 'Завершить показ' : 'Скрыть данные',
    icon: hidden.value ? 'i-lucide-eye' : 'i-lucide-eye-off',
    onSelect: present,
  },
  {
    label: 'Настройки',
    icon: 'i-lucide-settings',
    onSelect: () => navigate('Настройки'),
  },
  {
    label: 'О приложении',
    icon: 'i-lucide-info',
    onSelect: () => navigate('О приложении'),
  },
])
function shortcut(event: KeyboardEvent) {
  if (!event.metaKey || event.code !== 'Comma' || document.querySelector('dialog[open]')) return
  if (current.value.kind === 'welcome') return
  event.preventDefault()
  navigate(live.value || hidden.value ? 'Подключения' : 'Настройки')
}
const mobileMore = computed<DropdownMenuItem[][]>(() => {
  const sections: DropdownMenuItem[] = []
  const app: DropdownMenuItem[] = []
  for (const item of visibleTabs.value) {
    if (mobileTabs.value.includes(item)) continue
    const group = item.name === 'Настройки' || item.name === 'О приложении' ? app : sections
    group.push({ label: tabLabel(item.name), onSelect: () => navigate(item.name) })
  }
  return [sections, app].filter((group) => group.length)
})
watch(visibleTabs, (rows) => {
  if (!rows.some((t) => t.name === tab.value)) tab.value = 'Обзор'
})
const paused = ref(false)
const simulated = shallowRef(demo())
const data = computed(() => {
  const source = current.value
  switch (source.kind) {
    case 'snapshot':
      return source.data
    case 'live':
      return source.data.snapshot
    case 'demo':
      return simulated.value
    case 'welcome':
      throw new Error('No active dashboard')
  }
})
const activeDemo = useDemoDashboard(
  simulated,
  computed(() => !hidden.value && isDemo.value),
)
const publicDemo = useDemoDashboard(simulated, hidden)
const dashboard = computed(() => (hidden.value ? publicDemo.value : activeDemo.value))
const totals = computed(() =>
  isDemo.value ? dashboard.value.totals : live.value?.data.meter.report?.totals,
)
const now = ref(Date.now())
const currentCheck = computed(() => {
  const last = diagnosis.value.history.at(-1)
  if (live.value && !issue.value && last && data.value.wan !== false && now.value - last.at < 90000)
    return last
})
const checked = computed(() =>
  isDemo.value
    ? { internet: true, dns: true }
    : currentCheck.value
      ? {
          internet: currentCheck.value.internet.replies > 0,
          dns: currentCheck.value.dns.ok,
        }
      : undefined,
)
const latency = computed(() =>
  isDemo.value
    ? dashboard.value.measures.at(-1)
    : currentCheck.value
      ? {
          web: currentCheck.value.internet.ms,
          dns: currentCheck.value.dns.ms,
        }
      : undefined,
)
const serviceSummary = computed(() => {
  if (!live.value || !provider.value || !serviceScope.value || !slots.value.has('card.service')) return
  const state = serviceState.value
  const selected =
    state?.enabled && state.connected && !state.repair && !serviceUncertain.value && !state.reason
  return {
    name: provider.value.name,
    title:
      issue.value || (state?.enabled && data.value.wan === false)
        ? 'Нет связи'
        : selected
          ? state.names[state.selected] || serviceLabel.value
          : serviceLabel.value,
    detail:
      issue.value || serviceUncertain.value
        ? 'Обнови данные'
        : state?.installed
          ? 'Выбрано устройств · ' + state.devices.length
          : serviceIssue.value || (state ? 'Добавить профиль' : 'Проверяем состояние…'),
  }
})
const demoDevices = computed(() =>
  isDemo.value
    ? data.value.radios.flatMap((r) =>
        demoStations(r.frequency).map((d) => ({
          id: d.name,
          name: d.name,
          ip: '',
          online: true,
          frequency: r.frequency,
          signal: d.signal,
        })),
      )
    : [],
)
watch(tab, () => window.scrollTo({ top: 0 }))
const info = computed(() => [
  ['Модель', data.value.model],
  ['Версия OpenWrt', data.value.firmware],
  ['Платформа', data.value.target ?? '—'],
  ['Время работы', duration(data.value.uptime)],
  ['Протокол WAN', data.value.protocol?.toUpperCase() ?? '—'],
  ['Всего ОЗУ', Math.round(data.value.memory / 1024) + ' МБ'],
  ['Доступно ОЗУ', Math.round(data.value.available / 1024) + ' МБ'],
  [live.value ? 'Время обновления' : 'Время снимка', new Date(data.value.at).toLocaleString('ru-RU')],
  ...(system.value
    ? [
        ['Архитектура', system.value.arch ?? 'Нет данных'],
        ['Пакетный менеджер', system.value.manager ?? 'Не найден'],
        ['Источники HTTPS', system.value.feeds ?? 'Не определены'],
        ['Свободно в overlay', space(system.value.overlay)],
        ['Свободно в /tmp', space(system.value.tmp)],
        ['WAN / LAN', [system.value.wan ?? '—', system.value.lan ?? '—'].join(' / ')],
        ['IPv6', system.value.ipv6 ? 'Обнаружен' : 'Нет данных'],
        ['Зоны firewall', system.value.zones.join(', ') || 'Нет данных'],
        ['Компоненты', system.value.services.join(', ') || 'Нет данных'],
        ['Пакеты', system.value.packages.join(', ') || 'Нет данных'],
      ]
    : []),
])
function space(value: number | null) {
  return value === null
    ? 'Нет данных'
    : (value / 1024).toLocaleString('ru-RU', { maximumFractionDigits: 1 }) + ' МБ'
}
function leave() {
  sources.select({ kind: 'welcome' })
  tab.value = 'Обзор'
  paused.value = false
}
async function logoutPhone() {
  if (window.confirm('Завершить сеанс на телефоне? Для входа понадобятся новый код и компьютер.')) {
    try {
      if (await phoneLogout()) return
    } catch {
      /* The phone can reconnect and retry. */
    }
    window.alert('Не удалось завершить сеанс. Проверь подключение к домашней сети.')
  }
}
function changeSource(file?: Snapshot) {
  if (hidden.value) return
  sources.select(file ? { kind: 'snapshot', data: file } : { kind: 'demo' })
  if (!file) simulated.value = demo()
  paused.value = false
  tab.value = 'Обзор'
}
function togglePause() {
  paused.value = !paused.value
  if (!paused.value) simulated.value = demo(simulated.value)
}
function applyTheme() {
  const root = document.documentElement
  root.classList.toggle('dark', dark.value)
  root.classList.toggle('light', !dark.value)
  root.style.colorScheme = dark.value ? 'dark' : 'light'
}
function toggleTheme() {
  dark.value = !dark.value
  applyTheme()
  const root = document.documentElement
  // Commit one frame with the new palette before enabling hover transitions again.
  root.classList.add('changing-theme')
  requestAnimationFrame(() => requestAnimationFrame(() => root.classList.remove('changing-theme')))
  localStorage.setItem('theme', dark.value ? 'dark' : 'light')
}
let timer: number
let poll: number
onMounted(() => {
  applyTheme()
  if (preview) void sources.resume().then(diagnosis.value.run)
  else window.addEventListener('keydown', shortcut)
  if (onPhone && !hidden.value) void sources.resume()
  poll = window.setInterval(() => {
    if (!document.hidden && !busy.value)
      void sources.refresh().then(() => {
        if (preview && !currentCheck.value) void diagnosis.value.run()
        if (serviceScope.value && !issue.value && !busy.value && tab.value !== 'Фильтры')
          void service.request({ action: 'status' }, true)
      })
  }, 15000)
  timer = window.setInterval(() => {
    if (live.value) now.value = Date.now()
    if (isDemo.value && !paused.value) simulated.value = demo(simulated.value)
  }, 1000)
})
onUnmounted(() => {
  window.removeEventListener('keydown', shortcut)
  clearInterval(timer)
  clearInterval(poll)
})
</script>

<template>
  <main
    v-if="onPhone && current.kind === 'welcome'"
    class="mx-auto grid min-h-dvh max-w-md content-center gap-4 p-6"
  >
    <h1 class="text-2xl"><Wordmark /></h1>
    <p v-if="busy" class="sub" role="status">Загружаем состояние роутера…</p>
    <template v-else>
      <p class="sub" role="status">{{ issue || 'Открой домашнюю панель по HTTPS.' }}</p>
      <div class="flex flex-wrap gap-2">
        <UButton @click="sources.resume">Подключиться снова</UButton>
        <UButton to="/" color="neutral" variant="outline">К панели привязки</UButton>
      </div>
    </template>
  </main>
  <ConnectRouter
    v-else-if="!preview && current.kind === 'welcome'"
    :busy="busy"
    :issue="issue"
    :warning="warning"
    @connect="sources.connect"
    @forget="sources.forget"
    @demo="changeSource()"
    @snapshot="source?.open()"
    @hide="present"
  >
    <button class="icon-button" aria-label="Сменить тему" @click="toggleTheme">
      <Sun v-if="dark" :size="20" /><Moon v-else :size="20" />
    </button>
  </ConnectRouter>
  <div
    v-else-if="current.kind !== 'welcome'"
    :key="current.kind + String(hidden)"
    class="mx-auto max-w-[1580px] lg:grid lg:grid-cols-[208px_minmax(0,1fr)]"
    :class="{ 'md:max-lg:flex md:max-lg:min-h-dvh md:max-lg:flex-col': tab === 'Обзор' }"
  >
    <header
      class="sticky top-0 z-20 border-b border-default bg-default/95 backdrop-blur-xl lg:z-auto lg:h-dvh lg:overflow-auto lg:border-r lg:border-b-0"
    >
      <div
        class="flex items-center justify-between gap-3 px-4 pt-[calc(0.5rem+env(safe-area-inset-top))] pb-2 sm:px-8 lg:min-h-full lg:flex-col lg:items-stretch lg:justify-start lg:gap-0 lg:px-3 lg:py-5"
      >
        <button
          class="flex min-w-0 items-center gap-2.5 lg:pl-1 text-[16px] font-extrabold tracking-tight text-highlighted"
          @click="tab = 'Обзор'"
        >
          <BrandMark class="size-8 shrink-0" aria-hidden="true" />
          <span class="min-w-0 text-left"
            ><Wordmark class="block text-lg" />
            <span class="sub hidden truncate tracking-normal lg:block">{{
              hidden ? 'Демонстрация' : data.model
            }}</span></span
          >
        </button>
        <span v-if="preview" class="sub lg:hidden">Виртуальный роутер</span>
        <UDropdownMenu
          v-else
          :items="mobileActions"
          :modal="false"
          :content="{ align: 'end', sideOffset: 16, collisionPadding: 16 }"
          :ui="{
            content: 'min-w-52 rounded-2xl shadow-xl',
            viewport: 'divide-y-0 p-2',
            group: 'space-y-0.5 p-0 [&+&]:mt-2 [&+&]:border-t [&+&]:border-default [&+&]:pt-2',
            item: 'min-h-11 items-center gap-3 px-3 py-2 before:rounded-xl',
            itemLeadingIcon: 'size-5',
          }"
          class="lg:hidden"
        >
          <UButton
            aria-label="Действия"
            color="neutral"
            variant="soft"
            class="size-11 justify-center rounded-full"
          >
            <Menu :size="21" aria-hidden="true" />
          </UButton>
        </UDropdownMenu>
        <nav class="mt-4 hidden grow flex-col gap-4 lg:flex" aria-label="Разделы">
          <div v-for="group in groups" :key="group.label" :class="!group.label && 'mt-auto'">
            <h2 v-if="group.label" class="mb-1 px-3 text-xs font-bold tracking-normal text-muted">
              {{ group.label }}
            </h2>
            <template v-for="item in group.items" :key="item.name">
              <hr v-if="item.name === 'Настройки'" class="my-2 border-default" />
              <button
                class="flex w-full items-center gap-2.5 rounded-[10px] px-3 py-2 text-sm font-semibold transition-colors"
                :class="tab === item.name ? 'bg-brand/15 text-brand' : 'text-default hover:bg-muted'"
                :aria-current="tab === item.name ? 'page' : undefined"
                @click="navigate(item.name)"
              >
                <component class="shrink-0" :is="item.icon" :size="18" /><span class="truncate">{{
                  tabLabel(item.name)
                }}</span>
              </button>
            </template>
          </div>
        </nav>
      </div>
    </header>

    <main
      class="mx-auto w-full min-w-0 max-w-[1240px] px-4 pt-6 pb-[calc(6rem+env(safe-area-inset-bottom))] sm:px-6 lg:pt-5 lg:pb-5"
      :class="{ 'md:flex md:flex-1 md:flex-col': tab === 'Обзор' }"
    >
      <div class="mb-4 flex flex-wrap items-center gap-3">
        <h1 class="mr-auto min-w-0 text-[25px] tracking-[-0.035em] wrap-anywhere">
          {{ tabLabel(tab) }}
        </h1>
        <div v-if="isDemo" class="flex items-center gap-3">
          <span
            class="flex items-center gap-2 rounded-full bg-brand/10 px-3 py-1.5 text-xs font-bold text-brand"
          >
            <span
              class="size-1.5 rounded-full bg-current"
              :class="{ 'motion-safe:animate-pulse': !paused }"
            />{{ hidden ? 'Пример' : 'Деморежим' }}
          </span>
          <span v-if="tab === 'Обзор'" class="sub hidden tabular-nums sm:inline">{{
            time(data.at)
          }}</span>
          <button
            v-if="tab === 'Обзор'"
            class="icon-button size-8 border border-default bg-default"
            :aria-label="paused ? 'Продолжить демо' : 'Пауза'"
            @click="togglePause"
          >
            <Play v-if="paused" :size="14" /><Pause v-else :size="14" />
          </button>
        </div>
        <div v-else-if="live" class="flex flex-wrap items-center gap-3">
          <span class="text-sm font-bold" :class="issue ? 'text-warning' : 'text-upload'">{{
            issue ? 'Связь потеряна' : busy ? 'Обновляем…' : 'Подключено'
          }}</span>
          <span class="sub">Данные на {{ time(data.at) }}</span>
          <UButton v-if="issue" variant="soft" @click="onPhone ? sources.resume() : leave()"
            >Подключиться снова</UButton
          >
        </div>
        <div v-else class="flex flex-wrap items-center gap-3">
          <span class="sub">Снимок от {{ new Date(data.at).toLocaleString('ru-RU') }}</span>
          <UButton variant="soft" @click="changeSource()">Вернуться к демо</UButton>
        </div>
        <button
          v-if="!preview"
          :aria-pressed="hidden"
          class="hidden items-center gap-2 rounded-lg bg-brand/10 px-3 py-1.5 text-xs font-bold text-brand hover:bg-brand/15 lg:flex"
          @click="present"
        >
          <Eye v-if="hidden" :size="16" /><EyeOff v-else :size="16" />{{
            hidden ? 'Данные скрыты' : 'Скрыть данные'
          }}
        </button>
      </div>

      <p
        v-if="issue || warning"
        role="alert"
        class="mb-4 rounded-xl border border-warning/40 bg-warning/10 p-4 text-sm"
      >
        {{ issue || warning }}
      </p>
      <p v-if="extensionIssue" role="alert" class="mb-4 rounded-xl bg-warning/10 p-4 text-sm">
        {{ extensionIssue }}
      </p>
      <div v-if="tab === 'Обзор'" class="flex min-w-0 flex-1 flex-col gap-3.5">
        <OverviewHeader
          :data="data"
          :source="current.kind"
          :online="online"
          :offline="!!issue"
          :checked="checked"
          :service="serviceSummary"
          @open="navigate"
        />
        <button
          v-if="
            live &&
            !issue &&
            (data.wan === false || checked?.internet === false || checked?.dns === false)
          "
          class="flex items-center gap-2 rounded-xl bg-warning/10 p-3 text-left text-sm font-bold text-warning"
          @click="navigate('Диагностика')"
        >
          <ShieldAlert :size="18" />{{
            data.wan === false
              ? 'WAN отключён'
              : checked?.internet === false
                ? 'Нет ответа на ping'
                : 'DNS не отвечает'
          }}
          · Диагностика <ChevronRight class="ml-auto" :size="16" />
        </button>
        <div class="grid min-w-0 flex-1 gap-3.5 md:grid-cols-[minmax(0,1fr)_minmax(250px,26%)]">
          <TrafficChart
            :samples="data.samples"
            :live="isDemo || !!live"
            :counters="live?.data.counters"
          />
          <div class="grid min-w-0 gap-3.5 sm:max-md:grid-cols-2">
            <button
              v-if="totals || live"
              class="panel flex min-w-0 flex-col gap-3 text-left sm:max-md:col-span-2 transition hover:border-brand"
              @click="navigate('Трафик')"
            >
              <span
                class="headline flex w-full items-center justify-between font-extrabold text-highlighted"
                >Трафик <ChevronRight class="text-muted" :size="16"
              /></span>
              <span
                v-if="totals"
                class="grid w-full flex-1 grid-cols-2 divide-x divide-default md:grid-cols-1 md:divide-x-0 md:divide-y"
              >
                <span
                  v-for="row in totals"
                  :key="row.period"
                  class="flex flex-col justify-center gap-1 even:pl-3 md:odd:pb-3 md:even:pt-3 md:even:pl-0"
                >
                  <span class="sub">{{ row.period }}</span>
                  <strong class="text-xl tracking-tight text-highlighted tabular-nums xl:text-2xl">{{
                    volume(row.down + row.up)
                  }}</strong>
                </span>
              </span>
              <span v-else class="sub">{{
                live?.data.meter.state === 'off'
                  ? 'Настрой учёт за день и месяц на роутере.'
                  : 'Сводка недоступна. Проверь счётчики.'
              }}</span>
            </button>
            <div v-else class="panel space-y-4 sm:max-md:col-span-2">
              <h2 class="headline">Ресурсы</h2>
              <Resources :data="data" />
            </div>
            <NetworkPulse
              :data="data"
              :offline="!!issue"
              :demo="isDemo"
              :snapshot="current.kind === 'snapshot'"
              :latency="latency"
              @open="navigate"
            />
          </div>
        </div>
        <MetricCards v-if="live && extensions" :view="extensions" :data="data" />
      </div>
      <div v-else-if="tab === 'Устройства'" class="grid gap-3.5">
        <Devices
          v-if="live || isDemo"
          :key="live?.scope"
          :devices="live?.data.devices ?? demoDevices"
          :sources="live?.data.system.sources ?? []"
          :scope="live?.scope"
          :assignments="
            serviceScope && serviceState?.installed && !serviceUncertain
              ? serviceState.devices
              : undefined
          "
          @service="tab = 'service'"
        />
      </div>
      <div v-else-if="tab === 'Трафик'" class="grid min-w-0 grid-cols-1 gap-3.5">
        <div v-if="totals" class="grid gap-3.5 sm:grid-cols-2">
          <div v-for="row in totals" :key="row.period" class="panel tabular-nums">
            <h2 class="headline">{{ row.period }}{{ live ? ' · WAN' : '' }}</h2>
            <div class="my-1 text-2xl font-extrabold tracking-tight text-highlighted">
              {{ volume(row.down + row.up) }}
            </div>
            <div class="flex flex-wrap gap-4 text-sm font-semibold">
              <span class="text-brand">↓ {{ volume(row.down) }}</span
              ><span class="text-upload">↑ {{ volume(row.up) }}</span>
            </div>
          </div>
        </div>
        <TrafficChart :samples="data.samples" :live="isDemo || !!live" :counters="live?.data.counters" />
        <TrafficMeter
          :names="aliases(live.scope)"
          v-if="live"
          :readonly="!!preview"
          :data="live.data"
          :assignments="
            serviceScope && serviceState?.installed && !serviceUncertain
              ? serviceState.devices
              : undefined
          "
          :busy="busy || !!issue"
          :manage="sources.meter"
          @refresh="sources.refresh()"
        />
        <DeviceTraffic v-else-if="isDemo" :devices="dashboard.devices" />
        <p v-else class="sub">Снимок содержит только замеры WAN за время сбора.</p>
      </div>
      <div v-else-if="tab === 'Диагностика'" class="grid min-w-0 grid-cols-1 gap-3.5">
        <div v-if="live || isDemo" class="segments justify-self-start">
          <button class="segment" :aria-pressed="!radioView" @click="radioView = false">Интернет</button>
          <button class="segment" :aria-pressed="radioView" @click="radioView = true">Wi-Fi</button>
        </div>
        <template v-if="!radioView && (live || isDemo)">
          <ConnectionDiagnostics
            v-if="live"
            :data="live.data"
            :diagnosis="diagnosis"
            :busy="busy || !!issue"
            :service-name="provider?.name"
            :service="serviceScope ? (issue ? 'Нет связи с роутером' : serviceLabel) : undefined"
          />
          <Diagnostics v-if="isDemo" :demo="dashboard" />
        </template>
        <Radios
          v-else
          :radios="data.radios"
          :live="live?.data"
          :scope="live?.scope"
          :demo="isDemo"
          :at="data.at"
        />
      </div>
      <div v-else-if="tab === 'Роутер'" class="grid items-start gap-3.5 md:grid-cols-2">
        <div class="grid min-w-0 gap-3.5">
          <section class="panel">
            <h2 class="headline mb-6">Ресурсы роутера</h2>
            <Resources :data="data" />
            <p class="sub mt-5">
              {{ isDemo ? 'Демонстрационные показатели.' : 'Загрузка CPU усредняется за время сбора.' }}
              Расход памяти рассчитан по MemAvailable. Шкала температуры от 0 до 100 °C.
            </p>
          </section>
          <PanelRenderer
            v-if="live && slots.has('settings.sqm')"
            v-bind="panel('home.sqm')"
            :data="{ busy: busy || !!issue }"
          />
        </div>
        <section class="panel">
          <h2 class="headline mb-3">Сведения об устройстве</h2>
          <div class="mb-3 h-40 rounded-2xl bg-illustration"><RouterArt /></div>
          <dl class="divide-y divide-default text-sm">
            <div v-for="[field, value] in info" :key="field" class="flex justify-between gap-6 py-3">
              <dt class="shrink-0 text-muted">{{ field }}</dt>
              <dd class="text-right font-bold wrap-anywhere">{{ value }}</dd>
            </div>
          </dl>
        </section>
      </div>
      <template v-else-if="tab === 'Расширения'">
        <ExtensionManager
          v-if="extensions"
          :view="extensions"
          :archives="sources.archives"
          :busy="busy"
          :events="events"
          :phone="onPhone"
          @manage="sources.manage"
        />
        <p v-else class="panel">
          Не удалось проверить локальное хранилище расширений. Основные показатели доступны в обзоре.
        </p>
      </template>
      <PanelRenderer
        v-else-if="live && provider && serviceScope && tab === 'service'"
        v-bind="panel(provider.id)"
        :data="{
          devices: serviceDevices,
          state: serviceState,
          guard: slots.has('device.mode'),
          checkGuard: slots.has('check.guard'),
          busy,
          offline: !!issue,
          action: serviceAction,
          uncertain: serviceUncertain,
          issue: serviceIssue,
          note: serviceNote,
          label: serviceLabel,
        }"
      />
      <template v-else-if="live && serviceScope && tab === 'Маршруты' && routes && provider">
        <section class="panel space-y-3">
          <h2 class="headline">Маршруты</h2>
          <p v-if="serviceIssue" role="alert" class="text-warning">{{ serviceIssue }}</p>
          <p v-else-if="!serviceState?.installed" class="sub">
            Сначала добавь профиль в разделе «{{ provider.name }}».
          </p>
          <p v-else class="sub">{{ serviceNote || serviceLabel }}</p>
          <UButton
            variant="soft"
            :disabled="busy || !!issue"
            @click="service.request({ action: 'status' })"
            >Проверить состояние</UButton
          >
        </section>
        <PanelRenderer
          v-if="serviceState?.installed && !serviceState.repair && !serviceState.reason"
          v-bind="panel(routes.id)"
          :data="{
            state: serviceState,
            section: 'routes',
            rows: routeRows,
            editable: !busy && !issue && !serviceUncertain,
          }"
        />
      </template>
      <PanelRenderer
        v-else-if="tab === 'Фильтры' && live && slots.has('menu.adblock')"
        v-bind="panel('home.adblock')"
        :data="{ busy, offline: !!issue }"
      />
      <div v-else-if="tab === 'Подключения'" class="grid min-w-0 gap-3.5">
        <div class="segments justify-self-start rounded-full" role="group" aria-label="Подключения">
          <button
            v-for="name in connections"
            :key="name"
            class="segment min-h-8 rounded-full px-5"
            :aria-pressed="connection === name"
            @click="connection = name"
          >
            {{ name }}
          </button>
        </div>
        <div v-if="hidden" class="grid justify-items-center gap-2 py-20 text-center">
          <EyeOff :size="32" class="text-muted" />
          <h2>{{ connection === 'iPhone' ? 'Привязка iPhone скрыта' : 'Настройки Telegram скрыты' }}</h2>
          <p class="sub">Заверши показ, чтобы управлять подключением.</p>
        </div>
        <template v-else-if="connection === 'iPhone' && onPhone">
          <section class="panel space-y-3">
            <h2 class="headline flex items-center gap-2">
              <Smartphone :size="18" />Этот iPhone подключён
            </h2>
            <p class="sub">Новый телефон привязывается в приложении на компьютере.</p>
            <UButton variant="soft" @click="navigate('Настройки')">Настройки сеанса</UButton>
          </section>
        </template>
        <PanelRenderer
          v-else-if="connection === 'Telegram' && slots.has('settings.telegram')"
          v-bind="panel('home.telegram')"
          :data="{ busy: busy || !!issue, serviceName: provider?.name }"
        />
        <template v-else-if="connection === 'iPhone' && slots.has('settings.mobile')">
          <section
            v-if="provider && serviceScope"
            class="panel flex flex-wrap items-center justify-between gap-3"
          >
            <div class="min-w-0">
              <h2 class="headline">Серверы для iPhone</h2>
              <p
                v-if="serviceState && !serviceUncertain && !issue && !serviceState.reason"
                class="sub mt-1 wrap-anywhere"
              >
                На роутере · {{ serviceState.names.length }}
                <span v-if="serviceState.names[serviceState.selected]">
                  · {{ serviceState.names[serviceState.selected] }}</span
                >
              </p>
              <p v-else class="sub mt-1">{{ serviceLabel }}</p>
            </div>
            <UButton color="neutral" variant="soft" @click="navigate('service')"
              >Открыть {{ provider.name }}<ChevronRight :size="15"
            /></UButton>
          </section>
          <PanelRenderer
            v-bind="panel('home.mobile')"
            :data="{
              busy: busy || !!issue,
              serviceName: provider?.name,
              control: !!serviceScope && slots.has('check.guard'),
            }"
          />
        </template>
        <section v-else class="panel flex flex-wrap items-center gap-3">
          <span class="grid size-10 shrink-0 place-items-center rounded-full bg-brand/10 text-brand">
            <Send v-if="connection === 'Telegram'" :size="19" /><Smartphone v-else :size="19" />
          </span>
          <div class="min-w-0 flex-1 basis-52">
            <h2 class="headline">
              {{ connection === 'Telegram' ? 'Уведомления Telegram' : 'OWHome на iPhone' }}
            </h2>
            <p class="sub mt-1">
              Установи и включи расширение «{{
                connection === 'Telegram' ? 'Telegram' : 'Мобильная панель'
              }}».
            </p>
          </div>
          <UButton variant="soft" @click="navigate('Расширения')">Открыть расширения</UButton>
        </section>
      </div>
      <AppSettings
        v-else-if="tab === 'Настройки'"
        :dark="dark"
        :hidden="hidden"
        :phone="onPhone"
        :busy="busy"
        :router="live ? data.model : undefined"
        @theme="toggleTheme"
        @snapshot="source?.open()"
        @disconnect="leave"
        @router="navigate('Роутер')"
        @logout="logoutPhone"
      >
        <SettingsBackups
          v-if="live && (provider || slots.has('menu.adblock'))"
          :key="live.scope"
          :dns="slots.has('menu.adblock')"
          :service-name="provider?.name"
          :busy="busy || !!issue"
          :manage="sources.backups"
          :phone="onPhone"
          @restored="restored"
        />
      </AppSettings>
      <AppAbout v-else-if="tab === 'О приложении'" />
      <footer v-if="preview" class="sub mt-3 flex items-center gap-2">
        <CircleCheck :size="16" class="shrink-0 text-upload" />
        Виртуальный роутер. Данные обновляются каждые 15 секунд.
      </footer>
      <footer v-else class="sub mt-3 flex items-center gap-2">
        <CircleCheck v-if="!issue" :size="16" class="shrink-0 text-upload" />
        {{
          isDemo
            ? 'Демонстрационные данные. Роутер не подключён.'
            : issue
              ? 'Показаны данные последнего успешного чтения.'
              : live
                ? onPhone
                  ? 'Домашняя панель по HTTPS. Данные обновляются каждые 15 секунд.'
                  : 'Чтение по SSH. Пока окно открыто, данные обновляются каждые 15 секунд.'
                : 'Локальный снимок. Файл открыт только в этой вкладке.'
        }}
      </footer>
    </main>
    <nav
      aria-label="Разделы"
      class="pointer-events-none fixed inset-x-0 bottom-0 z-30 pt-2 pr-[max(0.75rem,env(safe-area-inset-right))] pb-[calc(0.5rem+env(safe-area-inset-bottom))] pl-[max(0.75rem,env(safe-area-inset-left))] lg:hidden"
    >
      <div
        class="pointer-events-auto mx-auto flex max-w-lg gap-0.5 rounded-full border border-default bg-default/90 p-1 shadow-lg backdrop-blur-xl"
      >
        <button
          v-for="item in mobileTabs"
          :key="item.name"
          class="flex min-h-12 min-w-0 flex-1 flex-col items-center justify-center gap-1 rounded-full px-0.5 py-1.5 text-center text-[11px] leading-tight font-bold"
          :class="tab === item.name ? 'bg-brand/10 text-brand' : 'text-muted hover:bg-muted'"
          :aria-label="tabLabel(item.name)"
          :aria-current="tab === item.name ? 'page' : undefined"
          @click="navigate(item.name)"
        >
          <component :is="item.icon" :size="20" aria-hidden="true" />
          <span class="max-w-full truncate">{{ tabLabel(item.name) }}</span>
        </button>
        <UDropdownMenu
          :items="mobileMore"
          :modal="false"
          :content="{ side: 'top', align: 'end', sideOffset: 12 }"
          :ui="{ content: 'min-w-48', item: 'min-h-10' }"
        >
          <button
            class="flex min-h-12 flex-1 flex-col items-center justify-center gap-1 rounded-full text-[11px] font-bold"
            :class="mobileTabs.some((t) => t.name === tab) ? 'text-muted' : 'bg-brand/10 text-brand'"
          >
            <Menu :size="20" />Ещё
          </button>
        </UDropdownMenu>
      </div>
    </nav>
  </div>
  <dialog
    ref="confirmReveal"
    class="panel m-auto w-[min(94vw,400px)] text-default backdrop:bg-slate-950/45"
  >
    <h2 class="headline">Показать свои данные?</h2>
    <p class="sub my-4">
      На экране снова могут появиться адрес роутера, снимок и личные настройки. Для живых данных
      потребуется новое подключение.
    </p>
    <div class="flex justify-end gap-3">
      <UButton variant="soft" autofocus @click="confirmReveal?.close()">Отмена</UButton>
      <UButton @click="switchMode(false)">Показать</UButton>
    </div>
  </dialog>
  <ImportDialog v-if="!preview && !hidden" ref="source" @load="changeSource" />
  <PhoneInput v-if="onPhone" ref="phoneInput" />
</template>
