import { testService, testRoutes } from './provider.mts'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { manifest, registrations, lifecycle, compatible } from '../packages/sdk/src/index.ts'

const load = (path: string) => JSON.parse(readFileSync(path + '/manifest.json', 'utf8'))
const catalog = (name: string) =>
  manifest.parse(JSON.parse(readFileSync('plugins/catalog/' + name, 'utf8')))
const example = load('examples/health')
test('declarations cannot opt into code, extra router capabilities, or hidden host integrations', () => {
  assert.ok(manifest.safeParse(example).success)
  for (const change of [
    { api: 2 },
    { id: '../health' },
    { version: '1.00.0' },
    { main: 'run.js' },
    { permissions: ['ssh'] },
    { permissions: ['dns.block'] },
    { permissions: [] },
    { contributes: ['device.mode'] },
    { publisher: 'home' },
  ]) {
    assert.ok(!manifest.safeParse({ ...example, ...change }).success, JSON.stringify(change))
  }
})
test('uninstalled and disabled plugins contribute nothing, including when a dependency disappears', () => {
  const provider = testService
  const routes = testRoutes
  assert.deepEqual(registrations([]), [])
  assert.deepEqual(
    registrations([
      { manifest: routes, enabled: true },
      { manifest: provider, enabled: false },
    ]),
    [],
  )
  for (const slot of ['device.mode', 'check.guard']) {
    assert.ok(
      registrations([{ manifest: provider, enabled: true }]).some(
        (x) => x.slot === slot && x.id === testService.id,
      ),
    )
  }
  const enabled = [provider, routes].map((m) => ({ manifest: m, enabled: true }))
  const events = lifecycle(enabled, [{ manifest: routes, enabled: true }])
  assert.deepEqual(events.map((e) => e.type).sort(), ['deactivate', 'deactivate', 'uninstall'])
})
test('all bundled manifests use API v1 and declare router constraints', () => {
  const packages = readdirSync('plugins/catalog').map(catalog)
  assert.equal(new Set(packages.map((x) => x.id)).size, 4)
  const ad = packages.find((x) => x.id === 'home.adblock')!
  assert.equal(compatible(ad, { firmware: '25.12.7', services: ['dnsmasq'] }), true)
  assert.equal(compatible(ad, { firmware: '25.12.7', services: [] }), false)
  assert.equal(compatible(ad, { firmware: '23.5.0', services: ['dnsmasq'] }), false)
})
