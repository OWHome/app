import { readFileSync } from 'node:fs'
import { testService } from './provider.mts'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createSources, type Command, type Reply } from '../src/features/router-session/index.ts'
import { demo } from '../src/entities/router/index.ts'

const raw =
  'model\tBoard\nfirmware\t25.12\nmem\t1\nmemory\t512\navailable\t12\nuptime\t2\ncpu\t10 1\ncpu\t20 4\ndone\n'
const target = { host: 'router.example', user: 'root', port: 22 }
test('real readings stay labelled stale on disconnect and are never replaced with examples', async () => {
  const state = createSources(async (msg) =>
    msg.op === 'connect' ? { raw, scope: 'scope' } : { error: 'offline' },
  )
  assert.equal(String(state.source.value.kind), 'welcome')
  await state.connect(target)
  await state.refresh()
  const actual = state.source.value
  assert.equal(actual.kind, 'live')
  if (actual.kind === 'live') assert.equal(actual.data.snapshot.model, 'Board')
  assert.match(state.issue.value, /связь|связи|доступ/i)
  state.select({ kind: 'snapshot', data: demo() })
  assert.equal(state.issue.value, '')
  assert.equal(state.source.value.kind, 'snapshot')
})
test('privacy cancels outstanding requests and blocks all future reads until reveal', async () => {
  const calls: Command[] = []
  let complete!: (result: Reply) => void
  const state = createSources((msg) => {
    calls.push(msg)
    return msg.op === 'connect'
      ? new Promise((r) => {
          complete = r
        })
      : Promise.resolve({})
  })
  const pending = state.connect(target)
  state.present(true)
  complete({ raw, scope: 'scope' })
  await pending
  await state.refresh()
  await state.connect(target)
  assert.deepEqual(
    calls.map((c) => c.op),
    ['connect', 'disconnect'],
  )
  assert.equal(state.source.value.kind, 'demo')
  state.present(false)
  assert.equal(String(state.source.value.kind), 'welcome')
})
test('a late poll cannot replace a snapshot or cause overlapping SSH sessions', async () => {
  let finish!: (result: Reply) => void
  let polls = 0
  const state = createSources((msg) => {
    if (msg.op === 'refresh') {
      polls++
      return new Promise((r) => {
        finish = r
      })
    }
    return Promise.resolve({ raw, scope: 'scope' })
  })
  await state.connect(target)
  const poll = state.refresh()
  await state.refresh()
  state.select({ kind: 'snapshot', data: demo() })
  finish({ raw })
  await poll
  assert.equal(polls, 1)
  assert.equal(state.source.value.kind, 'snapshot')
})
test('connecting never installs extensions, and privacy clears grants', async () => {
  const manifest = JSON.parse(readFileSync('plugins/catalog/adblock.json', 'utf8'))
  const installed = { catalog: [{ manifest, active: false, enabled: false }], installed: [] }
  const steps: string[] = []
  const controller = createSources(async (msg) => {
    steps.push(msg.op)
    if (msg.op === 'extensions') return { error: 'denied' }
    return { raw, scope: 'scope', extensions: installed }
  })
  await controller.connect(target)
  assert.deepEqual(steps, ['connect'])
  assert.equal(controller.issue.value, '')
  assert.deepEqual(controller.extensions.value, installed)
  controller.present(true)
  await controller.manage({ action: 'install', id: 'home.adblock' })
  assert.equal(controller.extensions.value, undefined)
  assert.equal(steps.includes('extensions'), false)
})
test('the DNS adapter requires an active permission and discards results after entering presentation mode', async () => {
  const manifest = JSON.parse(readFileSync('plugins/catalog/adblock.json', 'utf8'))
  const calls: Command[] = []
  let finish!: (result: Reply) => void
  const controller = createSources((msg) => {
    calls.push(msg)
    if (msg.op === 'dns')
      return new Promise((r) => {
        finish = r
      })
    return Promise.resolve({
      raw,
      scope: 'scope',
      extensions: { catalog: [], installed: [{ manifest, enabled: true, active: true }] },
    })
  })
  assert.equal((await controller.dns({ action: 'status' })).error, 'denied')
  assert.equal(calls.length, 0)
  await controller.connect(target)
  const pending = controller.dns({ action: 'status' })
  controller.present(true)
  finish({ dns: { personal: ['private.example.org'] } })
  assert.equal((await pending).error, 'cancelled')
  assert.equal((await controller.dns({ action: 'remove' })).error, 'denied')
  assert.equal(calls.filter((c) => c.op === 'dns').length, 1)
})
test('Service commands require their own grants and never carry a key from the WebView', async () => {
  const manifest = testService
  const calls: Command[] = []
  const controller = createSources(async (msg) => {
    calls.push(msg)
    if (msg.op === 'service') return { error: 'cancelled' }
    return {
      raw,
      scope: 'scope',
      extensions: { catalog: [], installed: [{ manifest, enabled: true, active: true }] },
    }
  })
  const intent = { action: 'device' as const, mac: '02:00:00:00:01:02', mode: 'strict' as const }
  assert.equal((await controller.service(intent)).error, 'denied')
  await controller.connect(target)
  assert.equal((await controller.service(intent)).error, 'cancelled')
  assert.equal(
    (await controller.service({ action: 'routes', routes: { split: true, rules: [] } })).error,
    'denied',
  )
  assert.equal((await controller.service({ action: 'updateRU' })).error, 'denied')
  assert.equal((await controller.service({ action: 'builtinRU' })).error, 'denied')
  assert.equal(
    (await controller.service({ action: 'pin', mac: intent.mac, index: 0 })).error,
    'cancelled',
  )
  assert.equal((await controller.service({ action: 'checkGuard', mac: intent.mac })).error, 'cancelled')
  assert.equal((await controller.service({ action: 'import', source: 'key' })).error, 'cancelled')
  assert.deepEqual(calls.at(-1), { op: 'service', action: 'import', source: 'key' })
  controller.present(true)
  assert.equal((await controller.service({ action: 'start' })).error, 'denied')
  assert.equal(calls.filter((c) => c.op === 'service' && c.action !== 'status').length, 4)
})
test('an explicit extension install never submits a router change', async () => {
  const catalog = ['adblock'].map((name) => ({
    manifest: JSON.parse(readFileSync('plugins/catalog/' + name + '.json', 'utf8')),
    enabled: false,
    active: false,
  }))
  const installed: typeof catalog = []
  const calls: string[] = []
  const c = createSources(async (msg) => {
    if (msg.op === 'extensions' && msg.action === 'install') {
      const item = catalog.find((row) => row.manifest.id === msg.id)!
      installed.push({ ...item, enabled: true, active: true })
      calls.push(msg.id)
    } else assert.equal(msg.op, 'connect')
    return {
      raw: raw.replace('firmware\t25.12', 'firmware\t25.12.7\narch\taarch64'),
      scope: 'scope',
      extensions: { catalog, installed },
    }
  })
  await c.connect(target)
  await c.manage({ action: 'install', id: 'home.adblock' })
  assert.deepEqual(calls, ['home.adblock'])
})
