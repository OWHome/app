import variant from '@jitl/quickjs-singlefile-cjs-release-sync'
import { newQuickJSWASMModuleFromVariant } from 'quickjs-emscripten-core'

// CJS and Vite expose the same variant under different default wrappers.
const load = () =>
  newQuickJSWASMModuleFromVariant('default' in variant ? (variant.default as typeof variant) : variant)
let engine: ReturnType<typeof load> | undefined
const bootstrap = `
globalThis.console = { warn(){}, error(){}, log(){} }
globalThis.structuredClone = v => JSON.parse(JSON.stringify(v))
globalThis.URL = class { constructor(s){Object.assign(this,JSON.parse(_text("url",s))) } }
globalThis.TextEncoder = class { encode(s){return {length:Number(_text("length",s))}} }
globalThis.TextDecoder = class { decode(bytes){return _text("decode", Array.from(bytes, c=>String.fromCharCode(c)).join(""))} }
globalThis.atob = s => _text("atob",s)
globalThis.btoa = s => _text("btoa",s)
`

function text(method: string, s: string) {
  if (s.length > 524288) throw Error()
  switch (method) {
    case 'url': {
      if (!s.startsWith('https://') || s.length > 8192) throw Error()
      const { username, hostname } = new URL(s)
      return JSON.stringify({ username, hostname })
    }
    case 'length':
      return String(new TextEncoder().encode(s).length)
    case 'decode':
      return new TextDecoder('utf-8', { fatal: true }).decode(Uint8Array.from(s, (c) => c.charCodeAt(0)))
    case 'atob':
      return atob(s)
    case 'btoa':
      return btoa(s)
    default:
      throw Error()
  }
}

export type PanelNode = string | [number, string, Record<string, unknown>, PanelNode[] | string]
export type PanelCall = { method: string; id: number; intent: unknown }
export async function createSandbox(code: string) {
  if (!code || code.length > 768 * 1024) throw Error('panel size')
  const module = await (engine ??= load())
  const vm = module.newContext()
  const rt = vm.runtime
  let deadline = performance.now() + 1500
  rt.setMemoryLimit(24 * 1024 * 1024)
  rt.setMaxStackSize(512 * 1024)
  rt.setInterruptHandler(() => performance.now() > deadline)
  const helper = vm.newFunction('_text', (method, arg) => {
    if (!method || !arg || vm.typeof(method) !== 'string' || vm.typeof(arg) !== 'string')
      throw Error('invalid')
    try {
      return vm.newString(text(vm.getString(method), vm.getString(arg)))
    } catch {
      throw Error('invalid text')
    }
  })
  vm.setProp(vm.global, '_text', helper)
  helper.dispose()
  function run(src: string, output = false) {
    const value = vm.unwrapResult(vm.evalCode(src))
    try {
      if (!output) return ''
      if (vm.typeof(value) !== 'string') throw Error('invalid view')
      return vm.getString(value)
    } finally {
      value.dispose()
    }
  }
  try {
    run(bootstrap)
    run(code)
  } catch (error) {
    vm.dispose()
    throw error
  }
  return {
    close() {
      if (vm.alive) vm.dispose()
    },
    send(message: unknown) {
      deadline = performance.now() + 500
      const json = JSON.stringify(message)
      if (json.length > 1200000) throw Error('input size')
      // All evaluation happens in QuickJS, never in the browser's JS realm.
      run('OWH.receive(' + JSON.stringify(json) + ')')
      const pending = rt.executePendingJobs(128)
      if (pending.error) {
        pending.error.dispose()
        throw Error('job')
      }
      if (rt.hasPendingJob()) throw Error('job limit')
      const result = run('OWH.flush()', true)
      if (result.length > 3 * 1024 * 1024) throw Error('view size')
      const view = JSON.parse(result) as { nodes: PanelNode[]; requests: PanelCall[] }
      if (!Array.isArray(view.nodes) || !Array.isArray(view.requests) || view.requests.length > 4)
        throw Error('invalid message')
      return view
    },
  }
}
