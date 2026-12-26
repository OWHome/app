// Bundle local resources for WKWebView without a server or relaxed file-origin checks.
import { readFileSync, writeFileSync } from 'node:fs'
import { Script } from 'node:vm'
import { resolve, dirname } from 'node:path'

const target = process.argv[2]
const data = (file, type) => 'data:' + type + ';base64,' + readFileSync(file).toString('base64')
const icon = data('dist/mark.svg', 'image/svg+xml')
const html = readFileSync('dist/index.html', 'utf8')
  .replace('./mark.svg', icon)
  .replace(/<script type="module" crossorigin src="(.+?)"><\/script>/, (_, path) => {
    const code = readFileSync(resolve('dist', path), 'utf8')
      .replaceAll(
        /new URL\(([\x60"'])\.\.\/mark\.svg\1,\s*import\.meta\.url\)\.href/g,
        JSON.stringify(icon),
      )
      // Single-file QuickJS includes a Vite preload helper. WKWebView loads
      // this bundle as a classic local script and never fetches chunks.
      .replaceAll('import.meta.resolve', 'undefined')
      .replaceAll('import.meta.url', 'document.baseURI')
    new Script(code)
    writeFileSync(resolve(target, 'app.js'), code)
    return '<script defer src="./app.js"></script>'
  })
  .replace(/<link rel="stylesheet" crossorigin href="(.+?)">/, (_, path) => {
    const sheet = resolve('dist', path)
    const css = readFileSync(sheet, 'utf8').replace(
      /url\(["']?([^)"']+\.woff2)["']?\)/g,
      (_, font) => 'url(' + data(resolve(dirname(sheet), font), 'font/woff2') + ')',
    )
    writeFileSync(resolve(target, 'app.css'), css)
    return '<link rel="stylesheet" href="./app.css">'
  })
if (!html.includes('./app.js') || !html.includes('./app.css') || html.includes('./assets/'))
  throw new Error('Unexpected Vite output')
writeFileSync(resolve(target, 'index.html'), html)
const example = readFileSync('examples/resources/manifest.json', 'utf8')
const pack = readFileSync('examples/resources/pack.mjs', 'utf8')
const guide = readFileSync('docs/extension-agent.md', 'utf8')
writeFileSync(resolve(target, 'manifest.json'), example)
writeFileSync(resolve(target, 'pack.mjs'), pack)
writeFileSync(
  resolve(target, 'OWHome-AGENTS.md'),
  guide +
    '\n## manifest.json\n\n```json\n' +
    example +
    '\n```\n\n## pack.mjs\n\n```js\n' +
    pack +
    '\n```\n',
)
