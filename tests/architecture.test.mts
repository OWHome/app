import { test } from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { preProcessFile } from 'typescript'

const layers = ['shared', 'entities', 'features', 'widgets', 'pages', 'app']
const sliced = new Set(['entities', 'features', 'widgets', 'pages'])
const root = resolve('src')

test('FSD slices depend on lower layers through their public API', () => {
  for (const file of readdirSync(root, { recursive: true, encoding: 'utf8' })) {
    if (!/\.(ts|vue)$/.test(file)) continue
    const [layer, slice] = file.split('/')
    assert.ok(layers.includes(layer), file)
    if (sliced.has(layer)) assert.ok(existsSync(join(root, layer, slice, 'index.ts')), file)
    const source = readFileSync(join(root, file), 'utf8')
    const script = file.endsWith('.vue')
      ? (source.match(/<script[^>]*>([\s\S]*?)<\/script>/)?.[1] ?? '')
      : source
    for (const { fileName: ref } of preProcessFile(script, true, true).importedFiles) {
      if (!ref.startsWith('@/') && !ref.startsWith('.')) continue
      const path = ref.startsWith('@/')
        ? ref.slice(2)
        : relative(root, resolve(root, dirname(file), ref))
      const [target, name, ...internal] = path.split('/')
      const edge = file + ' → ' + ref
      if (ref === '../../../../package.json' && slice === 'about') continue
      if (target === '..') {
        assert.match(path, /^\.\.\/(docs|examples)\/.+\?raw$/, edge)
      } else if (target === layer) {
        if (sliced.has(layer)) assert.equal(name, slice, edge)
      } else {
        assert.ok(layers.includes(target) && layers.indexOf(target) < layers.indexOf(layer), edge)
        if (sliced.has(target)) assert.ok(['', 'index.ts'].includes(internal.join('/')), edge)
      }
    }
  }
})
