import { test } from 'node:test'
import assert from 'node:assert/strict'
import { decodeLive } from '../src/entities/router/index.ts'
import { createSources, type Command } from '../src/features/router-session/index.ts'
import { diagnostic, recordHealth } from '../src/entities/router/index.ts'
const raw = 'model\tBoard\nmemory\t512\navailable\t12\nuptime\t80\ncpu\t10 1\ncpu\t20 4\ndone\n'
const mac = '02:00:00:00:01:02'
const d = {
  wan: true,
  local: 1.2,
  gateway: null,
  internet: { replies: 3, ms: 35.8 },
  dns: { ok: true, ms: 10 },
}
test('public diagnostics and service probes are explicit and fail closed while hidden', async () => {
  const calls: Command[] = []
  const c = createSources(async (msg) => {
    calls.push(msg)
    if (msg.op === 'diagnose') return { diagnostic: d }
    return { raw, scope: 'scope' }
  })
  assert.equal((await c.diagnose()).error, 'denied')
  await c.connect({ host: 'router.example', user: 'root', port: 22 })
  await c.refresh()
  assert.equal(
    calls.some((x) => x.op === 'diagnose'),
    false,
  )
  assert.deepEqual((await c.diagnose()).diagnostic, d)
  assert.deepEqual(calls.at(-1), { op: 'diagnose', checkService: false })
  c.present(true)
  assert.equal((await c.diagnose()).error, 'denied')
  assert.equal(calls.filter((x) => x.op === 'diagnose').length, 1)
})
test('measurements distinguish unknown fields, missing replies and observed latency', () => {
  assert.ok(diagnostic.safeParse(d).success)
  assert.ok(diagnostic.safeParse({ ...d, internet: { replies: 0, ms: null } }).success)
  for (const invalid of [
    { ...d, internet: { replies: 0, ms: 0 } },
    { ...d, dns: { ok: true, ms: null } },
    { ...d, local: Infinity },
    { ...d, a: 'private' },
  ])
    assert.equal(diagnostic.safeParse(invalid).success, false)
})
test('session outages use consecutive observations, end on recovery, and never span a sleep gap', () => {
  let h = recordHealth([], 10000, { wan: false, service: true })
  h = recordHealth(h, 25000, { wan: false, service: false })
  h = recordHealth(h, 40000, { wan: true, service: false })
  assert.equal(h.length, 2)
  assert.equal(h.find((x) => x.type === 'wan')?.end, 40000)
  assert.equal(h.find((x) => x.type === 'service')?.end, null)
  h = recordHealth(h, 240000, { wan: true, service: true })
  assert.equal(h.find((x) => x.type === 'service')?.end, 'unknown')
})
test('each radio gets only its stations and link rates, never neighbouring identifiers', () => {
  const record =
    'radio\t5180 36 80 1 -51 22 -95\nradio\t5180 36 80 0 - 20 -95\nstation\t' +
    mac +
    ' 5180 -51 433.3 866.7 0\nchannel\t0 5200 3\n'
  const reading = decodeLive(record + raw, 1000)
  assert.deepEqual(reading.wifi[0].stations, [{ id: mac, signal: -51, rx: 866.7, tx: 433.3 }])
  assert.equal(reading.wifi[1].stations.length, 0)
  assert.deepEqual(reading.wifi[0].channels, [[40, 3]])
  assert.equal(JSON.stringify(reading.snapshot).includes(mac), false)
})
