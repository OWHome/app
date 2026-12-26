import { test } from 'node:test'
import assert from 'node:assert/strict'
import { ref } from 'vue'
import { demo, useDemoDashboard, demoStations } from '../src/entities/router/index.ts'
import { contributions, extensionSchema } from '../src/entities/extension/index.ts'
import { serviceState } from '../src/features/router-session/index.ts'
import { testService } from './provider.mts'

test('the demo has normal station statistics and no simulated services', () => {
  const overview = useDemoDashboard(ref(demo()), ref(true)).value
  assert.ok(overview.devices.length && overview.totals.length)
  assert.ok(overview.devices.every((d) => !('mode' in d)))
  assert.equal(demoStations(5180).length + demoStations(2437).length, overview.devices.length)
  assert.equal(contributions().provider('menu.service'), undefined)
})
test('contributions exist only for the installed active provider', () => {
  const item = { manifest: testService, enabled: true, active: true }
  const slots = (row: unknown) => contributions(extensionSchema.parse({ installed: [row], catalog: [] }))
  assert.equal(slots(item).provider('menu.service')?.id, testService.id)
  assert.equal(slots({ ...item, active: false, enabled: false }).provider('menu.service'), undefined)
  const retired = {
    ...item,
    active: false,
    packageRequired: true,
    reason: 'packageRequired',
    manifest: { ...testService, permissions: [], contributes: [] },
  }
  assert.equal(slots(retired).cards.length, 0)
  assert.throws(() => slots({ ...retired, active: true }))
  assert.throws(() => slots({ ...retired, packageRequired: false }))
})
test('protocol names come from a verified profile for each row and never include key material', () => {
  const status = {
    installed: true,
    repair: false,
    enabled: true,
    connected: true,
    backup: false,
    free: 7777,
    names: ['North'],
    selected: 0,
    devices: [],
    routes: { split: false, rules: [] },
    protocols: ['Future protocol'],
  }
  assert.ok(serviceState.safeParse(status).success)
  assert.ok(!serviceState.safeParse({ ...status, protocols: [] }).success)
  assert.ok(!serviceState.safeParse({ ...status, credentials: 'private' }).success)
})
