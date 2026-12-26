import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createSources, type Command } from '../src/features/router-session/index.ts'
import { readFileSync } from 'node:fs'

test('only backup selectors cross the bridge and restore needs the enabled extension', async () => {
  const manifest = JSON.parse(readFileSync('plugins/catalog/adblock.json', 'utf8'))
  const calls: Command[] = []
  const raw = 'model\tBoard\nmemory\t512\navailable\t12\nuptime\t80\ncpu\t10 1\ncpu\t20 4\ndone\n'
  const c = createSources(async (msg) => {
    calls.push(msg)
    if (msg.op === 'backups') return { copies: { previousDNS: 1200 } }
    return {
      raw,
      scope: 'scope',
      extensions: { catalog: [], installed: [{ manifest, enabled: true, active: true }] },
    }
  })
  assert.equal((await c.backups({ action: 'status' })).error, 'denied')
  await c.connect({ host: 'router.example', user: 'root', port: 22 })
  assert.equal((await c.backups({ action: 'recover', copy: 'service' })).error, 'denied')
  assert.equal((await c.backups({ action: 'save', copy: 'dns' })).error, undefined)
  assert.deepEqual(calls.at(-1), { op: 'backups', action: 'save', copy: 'dns' })
  assert.equal((await c.backups({ action: 'recover', copy: 'previousDNS' })).error, undefined)
  assert.deepEqual(calls.at(-1), { op: 'backups', action: 'recover', copy: 'previousDNS' })
  assert.equal((await c.backups({ action: 'delete', copy: 'previousService' })).error, undefined)
  c.present(true)
  assert.equal((await c.backups({ action: 'delete', copy: 'dns' })).error, 'denied')
  assert.equal(calls.filter((x) => x.op === 'backups').length, 3)
})
