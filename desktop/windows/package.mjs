import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync, mkdtempSync, rmSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { gzipSync } from 'node:zlib'
import { webviewModule } from './webview.mjs'

const root = resolve(import.meta.dirname, '../..')
const desktop = import.meta.dirname
const dist = join(desktop, 'dist')
const scratch = mkdtempSync(join(dist, '.build-'))
const version = JSON.parse(readFileSync(join(root, 'package.json'))).version
if (!/^\d+\.\d+\.\d+$/.test(version)) throw Error('Invalid version')
const name = `OWHome-${version}-windows-x64.exe`
const output = join(root, 'release', name)
const common = ['build', '-mod=readonly', '-trimpath', '-buildvcs=false']
const digest = (data) => createHash('sha256').update(data).digest('hex')
const run = (bin, args, cwd, env = {}) =>
  execFileSync(bin, args, { cwd, env: { ...process.env, ...env }, stdio: 'inherit' })

function agent(command, name, extra = []) {
  const path = join(scratch, name)
  run('go', [...common, ...extra, '-ldflags=-s -w', '-o', path, './cmd/' + command], root, {
    GOOS: 'linux',
    GOARCH: 'arm64',
    CGO_ENABLED: '0',
  })
  const data = readFileSync(path)
  writeFileSync(join(dist, 'agents', name + '.gz'), gzipSync(data, { level: 9 }))
  return digest(data)
}

try {
  mkdirSync(join(root, 'release'), { recursive: true })
  mkdirSync(join(dist, 'agents'), { recursive: true })
  const guideDir = join(dist, 'guide')
  mkdirSync(guideDir, { recursive: true })
  const read = (file) => readFileSync(join(root, file), 'utf8')
  const manifest = read('examples/resources/manifest.json')
  const pack = read('examples/resources/pack.mjs')
  writeFileSync(join(guideDir, 'manifest.json'), manifest)
  writeFileSync(join(guideDir, 'pack.mjs'), pack)
  writeFileSync(
    join(guideDir, 'OWHome-AGENTS.md'),
    read('docs/extension-agent.md') +
      '\n## manifest.json\n\n```json\n' +
      manifest +
      '\n```\n\n## pack.mjs\n\n```js\n' +
      pack +
      '\n```\n',
  )
  const notify = agent('notifier', 'notify')
  const embedded = join(scratch, 'embedded.go')
  run(
    process.execPath,
    ['tools/phone-assets.mjs', join(dist, 'web'), join(dist, 'agents/notify.gz'), notify, embedded],
    root,
  )
  const overlay = join(scratch, 'overlay.json')
  writeFileSync(
    overlay,
    JSON.stringify({ Replace: { [join(root, 'cmd/mobile/embedded.go')]: embedded } }),
  )
  const panel = agent('mobile', 'panel', ['-overlay', overlay])
  run('go', ['run', '-mod=readonly', './resources', version], desktop)
  const flags = `-s -w -H=windowsgui -X openwrt.home/native.notifierHash=${notify} -X openwrt.home/native.panelHash=${panel}`
  run(
    'go',
    [
      ...common,
      webviewModule(scratch),
      '-tags=desktop,production',
      '-ldflags',
      flags,
      '-o',
      output,
      '.',
    ],
    desktop,
    {
      GOOS: 'windows',
      GOARCH: 'amd64',
      CGO_ENABLED: '0',
    },
  )
  writeFileSync(output + '.sha256', `${digest(readFileSync(output))}  ${name}\n`)
  console.log(output)
} finally {
  rmSync(scratch, { recursive: true, force: true })
}
