import { test } from 'node:test'
import assert from 'node:assert/strict'
import { decodeLive, mergeSamples, deviceList } from '../src/entities/router/index.ts'
import { snapshotSchema } from '../src/entities/router/index.ts'

const raw = [
  'model\tTest board',
  'firmware\t25.12.0',
  'wan\ttrue',
  'cpu\t100 20',
  'counter\t1.5 10 5',
  'counter\t2.5 1000010 500005',
  'cpu\t200 90',
  'uptime\t2',
  'memory\t1000',
  'available\t400',
  'arch\taarch64',
  'overlay\t2048',
  'tmp\t4096',
  'manager\tapk',
  'service\tdnsmasq',
  'lease\t02:00:00:00:00:01 192.0.2.3 laptop',
  'neighbor\t02:00:00:00:00:01 192.0.2.4 REACHABLE',
  'station\t02:00:00:00:00:01 5180 -55',
  'lease\t02:00:00:00:00:02 192.0.2.5 *',
  'done',
  '',
].join('\n')
test('live data has real counters and never leaks clients into the v1 export', () => {
  const { snapshot, devices, system } = decodeLive(raw, 5000)
  assert.deepEqual(snapshot.samples, [{ at: 5000, down: 8, up: 4 }])
  assert.equal(snapshot.cpu, 30)
  assert.equal(snapshot.temperature, null)
  assert.equal(system.manager, 'apk')
  assert.equal(system.overlay, 2048)
  assert.equal(snapshotSchema.safeParse({ ...snapshot, devices }).success, false)
  assert.ok(!JSON.stringify(snapshot).includes('laptop'))
})
test('identity follows MAC across DHCP changes and a lease alone is not proof of presence', () => {
  const { devices } = decodeLive(raw, 5000)
  assert.equal(devices.length, 2)
  assert.deepEqual(devices[0], {
    id: '02:00:00:00:00:01',
    name: 'laptop',
    ip: '192.0.2.4',
    online: true,
    frequency: 5180,
    signal: -55,
  })
  assert.equal(devices[1].online, false)
  assert.equal(deviceList(devices, { '02:00:00:00:00:01': 'Ноутбук' }, 'НОУТ')[0]?.name, 'Ноутбук')
  assert.equal(deviceList(devices, {}, '192.0.2.5').length, 1)
})
test('truncated, invalid or cross-session data cannot masquerade as fresh telemetry', () => {
  assert.throws(() => decodeLive(raw.replace('done', ''), 5000))
  assert.throws(() => decodeLive(raw.replace('400', '1001'), 5000))
  const { snapshot: s } = decodeLive(raw, 5000)
  const next = decodeLive(raw, 15000).snapshot
  assert.equal(mergeSamples(s, next).samples.length, 2)
  assert.equal(mergeSamples(s, { ...next, uptime: 1 }).samples.length, 1)
  assert.equal(mergeSamples(s, { ...next, samples: [] }).samples.length, 0)
})
