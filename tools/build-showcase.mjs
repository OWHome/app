import { fileURLToPath } from 'node:url'
import { build } from 'vite'

// Use the app's own Vue, Nuxt UI and Tailwind configuration, isolated from Nuxt.
const root = fileURLToPath(new URL('../', import.meta.url))
process.chdir(root)
await build({
  root,
  mode: 'showcase',
  base: '/preview/',
  build: {
    outDir: 'site/public/preview',
    emptyOutDir: true,
    rolldownOptions: { input: root + 'tools/showcase.html' },
  },
})
