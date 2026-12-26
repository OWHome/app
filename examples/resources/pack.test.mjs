import { test } from 'node:test'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, readFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import assert from 'node:assert/strict'
test('standalone example produces a valid SDK archive with a separate key', () => {
  const dir = mkdtempSync(join(tmpdir(), 'example-'))
  try {
    const key = join(dir, 'key.pem'),
      file = join(dir, 'example.owh')
    execFileSync(process.execPath, ['pack.mjs', 'keygen', key])
    const result = execFileSync(process.execPath, ['pack.mjs', 'pack', key, file], { encoding: 'utf8' })
    const checked = execFileSync('go', ['run', '../../cmd/extension', 'check', file], {
      encoding: 'utf8',
    })
    assert.ok(checked.includes('sample.resources 1.0.0'))
    assert.ok(checked.includes(result.trim()))
    assert.ok(!readFileSync(file).includes(readFileSync(key)))
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
