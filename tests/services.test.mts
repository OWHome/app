import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createSources, type Command } from '../src/features/router-session/index.ts'
import { sqmRates } from '@openwrt-home/sdk'

const raw =
  'model\tBoard\nfirmware\t25.12.7\nmem\t1\nmemory\t512\navailable\t12\nuptime\t2\ncpu\t10 1\ncpu\t20 4\ndone\n'
const target = { host: 'router.example', user: 'root', port: 22 }
function fixture(id: string) {
  const manifest = JSON.parse(readFileSync('plugins/catalog/' + id + '.json', 'utf8'))
  const calls: Command[] = []
  const controller = createSources(async (msg) => {
    calls.push(msg)
    return {
      raw,
      scope: 'scope',
      extensions: { catalog: [], installed: [{ manifest, enabled: true, active: true }] },
    }
  })
  return { controller, calls }
}
test('SQM accepts explicit rates and checks the active grant before crossing the bridge', async () => {
  const { controller, calls } = fixture('sqm')
  const rates = { action: 'apply' as const, down: 80, up: 35, overhead: 44 }
  assert.equal((await controller.sqm(rates)).error, 'denied')
  assert.ok(!sqmRates.safeParse({ ...rates, up: 0 }).success)
  assert.ok(!sqmRates.safeParse({ ...rates, down: 1001 }).success)
  assert.ok(!sqmRates.safeParse({ ...rates, overhead: 129 }).success)
  await controller.connect(target)
  assert.equal((await controller.sqm({ ...rates, up: 0 })).error, 'rates')
  await controller.sqm(rates)
  assert.deepEqual(calls.at(-1), { ...rates, op: 'sqm' })
  controller.present(true)
  assert.equal((await controller.sqm({ action: 'remove' })).error, 'denied')
  assert.equal(calls.filter((c) => c.op === 'sqm').length, 1)
})
test('Telegram never accepts a token, a recipient or arbitrary text from a page', async () => {
  const { controller, calls } = fixture('telegram')
  assert.equal((await controller.telegram({ action: 'status' })).error, 'denied')
  await controller.connect(target)
  const unsafe = { action: 'pair' as const, token: 'forged', chat: 99 }
  assert.equal((await controller.telegram(unsafe)).error, 'denied')
  assert.equal(
    (
      await controller.telegram({
        action: 'apply',
        options: { topics: ['cpu', 'cpu'], trafficGB: 0, expires: 0 },
      })
    ).error,
    'denied',
  )
  await controller.telegram({ action: 'pair' })
  assert.deepEqual(calls.at(-1), { op: 'telegram', action: 'pair' })
  controller.present(true)
  assert.equal((await controller.telegram({ action: 'test' })).error, 'denied')
  assert.equal(calls.filter((c) => c.op === 'telegram').length, 1)
})
test('a panel accepts only a native prompt and grants monitoring by default', async () => {
  const { controller, calls } = fixture('mobile')
  assert.equal((await controller.mobile({ action: 'status' })).error, 'denied')
  await controller.connect(target)
  const forged = { action: 'invite' as const, code: 'provided', approval: 'forged' }
  assert.equal((await controller.mobile(forged)).error, 'denied')
  assert.equal((await controller.mobile({ action: 'install', manage: true })).error, 'denied')
  await controller.mobile({ action: 'install', manage: false })
  assert.deepEqual(calls.at(-1), { op: 'mobile', action: 'install', manage: false })
  assert.equal(
    (await controller.mobile({ action: 'install', manage: true, full: true })).error,
    'denied',
  )
  await controller.mobile({ action: 'install', manage: false, full: true })
  assert.deepEqual(calls.at(-1), { op: 'mobile', action: 'install', manage: false, full: true })
  controller.present(true)
  assert.equal((await controller.mobile({ action: 'certificate' })).error, 'denied')
  assert.equal(calls.filter((c) => c.op === 'mobile').length, 2)
})
