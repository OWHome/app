import { test } from 'node:test'
import assert from 'node:assert/strict'
import { decodeLive } from '../src/entities/router/index.ts'
import { decode } from '../src/entities/router/index.ts'
import { createSources, type Command } from '../src/features/router-session/index.ts'

const raw =
  'model\tBoard\nmemory\t512\navailable\t12\nuptime\t80\ncpu\t10 1\ncpu\t20 4\ncounter\t79 5000 2000\ncounter\t80 5100 2300\ndone\n'
const mac = '02:00:00:00:01:02'
const period = 'meter\tactive\nperiod\t20261006 1791290101 1791289101 1 1791290103\n'
const aggregate =
  period + 'usage\tWAN 9000000 4500 6000000000 5000000\nusage\t' + mac + ' 800 300 5000 2000\n'
const history = 'trend\t1791290071 5 4000 3000\ntrend\t1791290101 5 3004000 6000\n'
const now = 1791290103000
test('port totals and history require the matching live hardware source and no clients', () => {
  const source = 'hw:wan:mt7530:4'
  const hw = 'wanSource\t' + source + '\nmeterSource\t' + source + '\n'
  const totals = period + 'usage\tWAN 9000000 4500 6000000000 5000000\n'
  const reading = decodeLive(hw + totals + history + raw, now)
  assert.equal(reading.counters.port, 'wan')
  assert.equal(reading.meter.report?.totals[1].down, 6)
  assert.deepEqual(reading.meter.report?.clients, [])
  assert.equal(reading.snapshot.samples.length, 2)
  assert.deepEqual(decode(hw + totals + raw, now), decode(raw, now))
  for (const bad of [
    hw + aggregate,
    hw.replace('mt7530', 'mac') + totals,
    'wanSource\tmissing\n' + totals,
  ]) {
    const live = decodeLive(bad + history + raw, now)
    assert.equal(live.meter.state, 'inactive')
    assert.equal(live.snapshot.samples.length, 1)
  }
  assert.equal(decodeLive('wanSource\tunavailable\n' + raw, now).counters.approximate, true)
})
test('WAN, device totals and one hour of speed samples stay separate from snapshots', () => {
  const reading = decodeLive(aggregate + history + raw, now)
  assert.equal(reading.meter.state, 'active')
  const report = reading.meter.report!
  assert.equal(report.partial, true)
  assert.equal(report.totals[0].down, 0.009)
  assert.equal(report.totals[1].down, 6)
  assert.equal(report.clients[0].id, mac)
  assert.deepEqual(report.clients[0].traffic.Сегодня, [800 / 1e9, 300 / 1e9])
  assert.equal(reading.snapshot.samples.length, 2)
  assert.equal(reading.snapshot.samples[0].down, 0.8)
  assert.equal(reading.snapshot.samples[0].at, now - 2000)
  assert.equal(reading.devices.length, 0)
  assert.deepEqual(decode(aggregate + history + raw, now), decode(raw, now))
})
test('unavailable, stale or invalid counters never replace the independent live snapshot', () => {
  for (const bad of [
    '',
    period,
    'meter\toff\n',
    aggregate.replace('9000000', '-1'),
    aggregate.replace('1791290103', '1791290300'),
    aggregate.replace(mac, 'invalid'),
    aggregate + 'usage\tWAN 1 2 3 4\n',
    aggregate.replace('9000000', '9007199254740993'),
  ]) {
    const live = decodeLive(bad + raw, now)
    assert.equal(live.meter.report, undefined)
    assert.equal(live.snapshot.model, 'Board')
  }
})
test('a meter needs no extensions and cannot run in presentation mode', async () => {
  const calls: Command[] = []
  const c = createSources(async (msg) => {
    calls.push(msg)
    return msg.op === 'meter' ? { meterUpdated: true } : { raw, scope: 'scope' }
  })
  assert.equal((await c.meter('install')).error, 'denied')
  await c.connect({ host: 'router.example', user: 'root', port: 22 })
  assert.equal((await c.meter('install')).meterUpdated, true)
  c.present(true)
  assert.equal((await c.meter('remove')).error, 'denied')
  assert.equal(calls.filter((msg) => msg.op === 'meter').length, 1)
})
