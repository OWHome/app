import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createSources, type Bridge, type Reply } from '../src/features/router-session/index.ts'
import { phoneBridge } from '../src/features/router-session/api/phone.ts'
import { readFileSync } from 'node:fs'

const raw =
  'model\tBoard\nfirmware\t25.12.7\nmem\t1\nmemory\t512\navailable\t12\nuptime\t2\ncpu\t10 1\ncpu\t20 4\ndone\n'
const target = { host: 'router.example', user: 'root', port: 22 }
const empty = { catalog: [], installed: [] }
const file = (name: string, content = name) => new File([content], name)
const sample = JSON.parse(readFileSync('examples/health/manifest.json', 'utf8'))
const installed = { catalog: [], installed: [{ manifest: sample, enabled: true, active: true }] }

async function setup(install: (content: string, id?: string) => Promise<Reply>) {
  const calls: string[] = []
  const bridge: Bridge = async (command) => {
    if (command.op === 'connect') return { scope: 'session', raw, extensions: empty }
    if (command.op === 'extensions' && command.action === 'file') {
      const content = atob(command.archive)
      calls.push(content)
      return install(content, command.id)
    }
    return {}
  }
  const sources = createSources(bridge)
  await sources.connect(target)
  return { sources, calls, batch: sources.archives }
}

test('multiple files use separate requests, defer missing dependencies and keep individual results', async () => {
  let ready = false
  let active = 0
  const { sources, calls, batch } = await setup(async (name) => {
    active++
    assert.equal(active, 1)
    await Promise.resolve()
    active--
    if (name === 'dependent' && !ready) return { error: 'dependency' }
    if (name === 'bad') return { error: 'archive' }
    if (name === 'declined') return { error: 'cancelled' }
    if (name === 'base') ready = true
    return { extensions: installed }
  })
  await batch.start([
    file('first.owh', 'dependent'),
    file('same.owh', 'bad'),
    file('same.owh', 'declined'),
    file('base.OWH', 'base'),
  ])
  assert.deepEqual(calls, ['dependent', 'bad', 'declined', 'base', 'dependent'])
  assert.deepEqual(
    batch.rows.map((row) => row.state),
    ['done', 'error', 'skipped', 'done'],
  )
  assert.match(batch.rows[1].message, /подпис/)
  assert.equal(batch.running, false)
  assert.equal(sources.busy.value, false)
  assert.equal(sources.extensions.value?.installed[0].manifest.id, sample.id)
  assert.equal(sources.extensionIssue.value, '')
  batch.clear()
  assert.equal(batch.rows.length, 0)
})

test('bad files stay local, a dependency cycle terminates and a single update stays bound to its ID', async () => {
  const { calls, batch } = await setup(async (name, id) => {
    if (name === 'valid') {
      assert.equal(id, sample.id)
      return { extensions: installed }
    }
    return { error: 'dependency' }
  })
  const broken = file('broken.owh')
  broken.arrayBuffer = async () => {
    throw new Error('test')
  }
  await batch.start([
    file('not.json'),
    file('empty.owh', ''),
    new File([new Uint8Array(384 * 1024 + 1)], 'large.owh'),
    broken,
    file('a.owh'),
    file('b.owh'),
  ])
  assert.deepEqual(calls, ['a.owh', 'b.owh'])
  assert.ok(batch.rows.every((row) => row.state === 'error' && row.message))
  await batch.start([file('test.zip', 'valid')], sample.id)
  assert.equal(batch.rows[0].state, 'done')
  assert.equal(calls.length, 3)
})

test('stop finishes an active confirmation without starting the rest or an overlapping batch', async () => {
  let finish!: (r: Reply) => void
  let ready!: () => void
  const sent = new Promise<void>((resolve) => {
    ready = resolve
  })
  const { sources, calls, batch } = await setup(
    () =>
      new Promise((resolve) => {
        finish = resolve
        ready()
      }),
  )
  const pending = batch.start([file('first.owh'), file('second.owh')])
  await sent
  assert.equal(sources.busy.value, true)
  await batch.start([file('overlap.owh')])
  batch.stop()
  finish({ extensions: installed })
  await pending
  assert.deepEqual(calls, ['first.owh'])
  assert.deepEqual(
    batch.rows.map((r) => r.state),
    ['done', 'skipped'],
  )
  assert.equal(sources.busy.value, false)
})

test('presentation mode discards file names and invalidates reads before they can reach another session', async () => {
  const { sources, calls, batch } = await setup(async () => ({ extensions: installed }))
  let finish!: (r: ArrayBuffer) => void
  const slow = file('secret.owh', 'x')
  slow.arrayBuffer = () =>
    new Promise((resolve) => {
      finish = resolve
    })
  const pending = batch.start([slow, file('second.owh')])
  sources.present(true)
  await batch.start([file('hidden.owh')])
  sources.present(false)
  await sources.connect(target)
  finish(new Uint8Array([120]).buffer)
  await pending
  assert.deepEqual(calls, [])
  assert.deepEqual(batch.rows, [])
  assert.equal(sources.busy.value, false)
})

test('full mobile panel forwards the selected bytes and target to the original approval flow', async (t) => {
  const sent: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, options: RequestInit) => {
    sent.push(JSON.parse(String(options.body)))
    return Response.json({ dashboard: { error: 'archive' } })
  })
  const phone = phoneBridge(async () => {
    throw Error('unexpected second file picker')
  })
  const data = btoa('signed archive')
  const result = await phone({ op: 'extensions', action: 'file', archive: data, id: sample.id })
  assert.deepEqual(sent, [
    {
      action: 'dashboard',
      dashboard: { op: 'extensions', extension: { action: 'install', id: sample.id, archive: data } },
    },
  ])
  assert.equal(result.error, 'archive')
})
