// This entry runs entirely inside the QuickJS WASM instance. No DOM, native
// bridge, credentials, timers, storage or network are exposed to this realm.
import { createRenderer, h, shallowRef } from '@vue/runtime-core'
import Panel from 'owh:panel'

const input = shallowRef({})
const requests = []
const pending = new Map()
const elements = new Map()
let seq = 0
function call(method, intent) {
  return new Promise((resolve) => {
    const id = ++seq
    pending.set(id, resolve)
    requests.push({ id, method, intent })
  })
}
const host = (intent) => call('host', intent)
const request = (intent) => call('request', intent)

function node(tag, text) {
  const id = ++seq
  const el = {
    id,
    tag,
    text,
    props: {},
    children: [],
    click() {
      requests.push({ method: 'pick', id })
    },
  }
  elements.set(id, el)
  return el
}
function detach(el) {
  if (el.parent) el.parent.children.splice(el.parent.children.indexOf(el), 1)
  el.parent = null
}
function drop(el) {
  elements.delete(el.id)
  for (const child of el.children) drop(child)
}
const renderer = createRenderer({
  createElement: (tag) => node(tag),
  createText: (text) => node('#', text),
  createComment: () => node('#', ''),
  setText: (el, text) => (el.text = text),
  setElementText(el, text) {
    for (const child of el.children) drop(child)
    el.children = []
    el.text = text
  },
  parentNode: (el) => el.parent,
  nextSibling: (el) => el.parent?.children[el.parent.children.indexOf(el) + 1],
  insert(el, parent, anchor) {
    detach(el)
    el.parent = parent
    parent.text = undefined
    parent.children.splice(anchor ? parent.children.indexOf(anchor) : parent.children.length, 0, el)
  },
  remove(el) {
    detach(el)
    drop(el)
  },
  patchProp(el, key, prev, next) {
    el.props[key] = next
  },
})
const root = node('root')
const app = renderer.createApp({ render: () => h(Panel, { ...input.value, host, request }) })
let failed = false
app.config.errorHandler = () => {
  failed = true
}
function view(el) {
  if (el.tag === '#') return el.text
  const props = {}
  for (const [k, v] of Object.entries(el.props)) {
    if (k.startsWith('on')) {
      if (v) props[k] = true
    } else if (v != null) props[k] = v
  }
  return [el.id, el.tag, props, el.text ?? el.children.map(view)]
}
export function receive(json) {
  const msg = JSON.parse(json)
  if (msg.type === 'mount') {
    input.value = msg.data
    app.mount(root)
  }
  if (msg.type === 'props') input.value = msg.data
  if (msg.type === 'reply') {
    const done = pending.get(msg.id)
    pending.delete(msg.id)
    done?.(msg.data)
  }
  if (msg.type === 'event') {
    const el = elements.get(msg.id)
    if (!el || el.props.disabled) return
    const target = msg.data
    if (msg.file) el.files = [{ size: msg.file.size, text: async () => msg.file.text }]
    el.model?.(msg.event, target)
    const fn = el.props['on' + msg.event[0].toUpperCase() + msg.event.slice(1)]
    if (fn) fn({ target, currentTarget: target, preventDefault() {} })
    el.files = undefined
  }
}
export function flush() {
  if (failed) throw Error('panel')
  return JSON.stringify({ nodes: root.children.map(view), requests: requests.splice(0) })
}
