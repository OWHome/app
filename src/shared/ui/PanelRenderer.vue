<script lang="ts" setup>
import { h, onMounted, onUnmounted, ref, shallowRef, watch, type VNode } from 'vue'
import UButton from '@nuxt/ui/components/Button.vue'
import { createSandbox, type PanelNode, type PanelCall } from '../lib/panel'
const props = defineProps<{
  load: () => Promise<string>
  data: Record<string, unknown>
  dispatch: (call: PanelCall) => Promise<unknown>
}>()
const tags = new Set(
  'button caption details div fieldset form h2 input label legend li ol option p section select span strong summary table tbody td textarea th thead tr ul svg path circle rect line polyline polygon ellipse g ow-button'.split(
    ' ',
  ),
)
const attributes = new Set(
  'class role aria-label aria-checked aria-pressed aria-expanded aria-hidden title disabled value checked placeholder maxlength type min max step autocomplete autocapitalize spellcheck hidden required rows accept scope color variant size width height viewBox fill stroke stroke-width stroke-linecap stroke-linejoin d cx cy x y x1 y1 x2 y2 r rx ry points'.split(
    ' ',
  ),
)
const nodes = shallowRef<PanelNode[]>([])
const failed = ref(false)
const loaded = ref(false)
let sandbox: Awaited<ReturnType<typeof createSandbox>> | undefined
let alive = true
const files = new Map<number, HTMLInputElement>()
let actions = 0
function stop() {
  failed.value = true
  sandbox?.close()
  sandbox = undefined
  files.clear()
}
function send(msg: unknown) {
  if (!alive || !sandbox) return
  try {
    const view = sandbox.send(msg)
    nodes.value = view.nodes
    loaded.value = true
    for (const call of view.requests) {
      if (!Number.isSafeInteger(call.id) || ++actions > 12) throw Error()
      if (call.method === 'pick') {
        if (navigator.userActivation?.isActive !== false) files.get(call.id)?.click()
      } else {
        void props
          .dispatch(call)
          .then((data) => send({ type: 'reply', id: call.id, data }))
          .catch(stop)
      }
    }
  } catch {
    stop()
  }
}
onMounted(async () => {
  try {
    const src = await props.load()
    if (!alive) return
    const runtime = await createSandbox(src)
    if (!alive) {
      runtime.close()
      return
    }
    sandbox = runtime
    send({ type: 'mount', data: props.data })
  } catch {
    stop()
  }
})
onUnmounted(() => {
  alive = false
  sandbox?.close()
  files.clear()
})
watch(
  () => JSON.stringify(props.data),
  () => send({ type: 'props', data: props.data }),
)
async function event(id: number, name: string, e: Event) {
  if (name === 'submit') e.preventDefault()
  const t = e.currentTarget as HTMLInputElement
  const data = { value: t.value, checked: t.checked }
  const picked = name === 'change' && t.type === 'file' ? t.files?.[0] : undefined
  let file
  if (picked) {
    t.value = ''
    try {
      file = { size: picked.size, text: picked.size <= 524288 ? await picked.text() : '' }
    } catch {
      stop()
      return
    }
  }
  actions = 0
  send({ type: 'event', id, event: name, data, file })
}
function tree() {
  let count = 0
  function render(n: PanelNode, depth = 0): string | VNode {
    if (++count > 18000 || depth > 48) throw Error()
    if (typeof n === 'string') return n
    const [id, tag, raw, children] = n
    if (!Number.isSafeInteger(id) || !tags.has(tag)) throw Error()
    const attrs: Record<string, unknown> = { key: id }
    for (const [k, v] of Object.entries(raw)) {
      if (attributes.has(k) && ['string', 'boolean', 'number'].includes(typeof v)) {
        if ((k === 'fill' || k === 'stroke') && !['none', 'currentColor'].includes(String(v))) continue
        attrs[k] = v
      }
    }
    if (tag === 'input' && attrs.type === 'file') {
      attrs.ref = (el: unknown) =>
        el instanceof HTMLInputElement ? files.set(id, el) : files.delete(id)
    }
    if (tag === 'form' || raw.onSubmit) attrs.onSubmit = (e: Event) => event(id, 'submit', e)
    if (raw.onClick) attrs.onClick = (e: Event) => event(id, 'click', e)
    if (raw.onInput || raw['onUpdate:modelValue']) attrs.onInput = (e: Event) => event(id, 'input', e)
    if (raw.onChange || raw['onUpdate:modelValue']) attrs.onChange = (e: Event) => event(id, 'change', e)
    const inner =
      typeof children === 'string' ? children : children.map((child) => render(child, depth + 1))
    return tag === 'ow-button' ? h(UButton, attrs, { default: () => inner }) : h(tag, attrs, inner)
  }
  try {
    return nodes.value.map((n) => render(n))
  } catch {
    stop()
    return []
  }
}
</script>
<template>
  <section v-if="failed" class="panel text-warning" role="alert">
    Панель остановлена. Проверь подписанный пакет в разделе «Расширения».
  </section>
  <section v-else-if="!loaded" class="panel sub" role="status">Загружаем расширение…</section>
  <tree v-else />
</template>
