import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createSandbox } from '../src/shared/lib/panel/index.ts'
import { panelAdapter } from '../src/features/router-session/index.ts'
import type { createSources, useService } from '../src/features/router-session/index.ts'

test('WASM realm has no browser, network, DOM, native or node bindings', async () => {
  const vm = await createSandbox(
    `var OWH={receive(){},flush(){return JSON.stringify({nodes:[typeof window,typeof document,typeof fetch,typeof webkit,typeof process,typeof require,typeof localStorage,typeof WebAssembly,new URL('https://магазин.рф').hostname],requests:[]})}}`,
  )
  try {
    const { nodes } = vm.send({})
    assert.deepEqual(nodes, [...Array(8).fill('undefined'), 'xn--80aairftm.xn--p1ai'])
  } finally {
    vm.close()
  }
})
test('over-budget guests are interrupted and cannot keep scheduling tasks', async () => {
  for (const loop of ['while(true){}', 'const run=()=>Promise.resolve().then(run);run()']) {
    const vm = await createSandbox('var OWH={receive(){' + loop + '},flush(){return ""}}')
    try {
      assert.throws(() => vm.send({}))
    } finally {
      vm.close()
    }
  }
})
test('a panel cannot borrow another installed module or supply hidden intent fields', async () => {
  const s = {
    extensions: {
      value: {
        installed: ['home.adblock', 'home.service'].map((id) => ({
          active: true,
          manifest: {
            id,
            version: '1.0.0',
            contributes: id === 'home.adblock' ? ['menu.adblock'] : ['menu.service'],
          },
        })),
      },
    },
    dns: async () => ({ ok: true }),
  }
  const panel = panelAdapter(
    s as unknown as ReturnType<typeof createSources>,
    {} as ReturnType<typeof useService>,
  )('home.adblock')
  const call = (intent: unknown, method = 'host') => panel.dispatch({ method, id: 1, intent })
  assert.deepEqual(await call({ action: 'status' }), { ok: true, supportsSources: true })
  await call({ action: 'refresh' })
  const config = {
    auto: true,
    personal: [],
    feed: [],
    sources: { mobile: true, russian: false, shadow: true, daily: true },
  }
  await call({ action: 'apply', config })
  await assert.rejects(
    call({
      action: 'apply',
      config: { ...config, sources: { ...config.sources, url: 'https://example.com' } },
    }),
  )
  await assert.rejects(call({ action: 'status', approval: 'forged' }))
  await assert.rejects(call({ action: 'start' }, 'request'))
  s.extensions.value.installed[0].active = false
  await assert.rejects(call({ action: 'status' }))
})
