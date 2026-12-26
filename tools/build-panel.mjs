// Build one checkout in isolation. Never run this over an untrusted source tree.
import { build } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readFileSync, writeFileSync, mkdirSync, mkdtempSync, rmSync, existsSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
const [source, key, archive, ...resources] = process.argv.slice(2)
if (!source || !key || !archive) throw Error('Expected checkout, Ed25519 key path, output.owh')
const root = fileURLToPath(new URL('../', import.meta.url))
const sdk = join(root, 'packages/sdk')
const panel = join(sdk, 'panel')
const pkg = resolve(source)
if (existsSync(archive)) throw Error('Choose a new archive path or move the previous package')
const tempDir = join(root, '.local-build')
mkdirSync(tempDir, { recursive: true })
const work = mkdtempSync(join(tempDir, 'panel-'))
try {
  const config = join(work, 'tsconfig.json')
  const paths = Object.fromEntries(
    ['vue', 'zod', '@lucide/vue'].map((name) => [name, [join(root, 'node_modules', name)]]),
  )
  paths['@nuxt/ui/*'] = [join(root, 'node_modules/@nuxt/ui/dist/runtime/*')]
  paths['@openwrt-home/sdk'] = [join(sdk, 'src/index.ts')]
  writeFileSync(
    config,
    JSON.stringify({
      extends: join(root, 'tsconfig.json'),
      compilerOptions: { paths },
      include: [join(pkg, '*.ts'), join(pkg, '*.vue')],
    }),
  )
  execFileSync(join(root, 'node_modules/.bin/vue-tsc'), ['--noEmit', '-p', config], {
    cwd: root,
    stdio: 'inherit',
  })
} finally {
  rmSync(work, { recursive: true, force: true })
}
const result = await build({
  root,
  configFile: false,
  publicDir: false,
  logLevel: 'error',
  plugins: [vue({ template: { compilerOptions: { hoistStatic: false } } })],
  define: {
    'process.env.NODE_ENV': '"production"',
    __VUE_OPTIONS_API__: true,
    __VUE_PROD_DEVTOOLS__: false,
    __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: false,
  },
  resolve: {
    dedupe: ['@vue/runtime-core', '@vue/shared', '@vue/reactivity', 'zod', '@lucide/vue'],
    alias: [
      { find: 'owh:panel', replacement: join(pkg, 'Panel.vue') },
      { find: /^vue$/, replacement: join(panel, 'vue.js') },
      { find: '@nuxt/ui/components/Button.vue', replacement: join(panel, 'button.js') },
      { find: '@openwrt-home/sdk', replacement: join(sdk, 'src/index.ts') },
    ],
  },
  build: {
    write: false,
    target: 'es2022',
    minify: 'oxc',
    lib: { entry: join(panel, 'guest.js'), name: 'OWH', formats: ['iife'] },
  },
})
const output = [result].flat().flatMap((r) => r.output)
if (output.length !== 1 || output[0].type !== 'chunk') throw Error('A panel must be self-contained')
const manifest = join(pkg, 'manifest.json')
const stage = mkdtempSync(join(tempDir, 'sign-'))
try {
  const file = join(stage, 'panel.js')
  writeFileSync(file, output[0].code)
  execFileSync(
    'go',
    [
      'run',
      './cmd/extension',
      'pack',
      manifest,
      resolve(key),
      resolve(archive),
      file,
      ...resources.map((name) => resolve(name)),
    ],
    {
      cwd: root,
      stdio: 'inherit',
    },
  )
} finally {
  rmSync(stage, { recursive: true, force: true })
}
console.log(JSON.parse(readFileSync(manifest, 'utf8')).name, '·', output[0].code.length, 'JS bytes')
