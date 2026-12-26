import tailwindcss from '@tailwindcss/vite'
import { version } from '../package.json' with { type: 'json' }

import { sitePaths } from './shared/sitePaths'

export default defineNuxtConfig({
  compatibilityDate: '2026-01-01',
  devtools: { enabled: false },
  css: ['@fontsource-variable/manrope', '~/assets/main.css'],
  vite: { plugins: [tailwindcss()] },
  app: {
    head: {
      htmlAttrs: { lang: 'ru' },
      link: [{ rel: 'icon', href: '/mark.svg', type: 'image/svg+xml' }],
    },
  },
  runtimeConfig: {
    public: { siteUrl: '', downloadUrl: '', version, interactivePreview: true },
  },
  nitro: {
    prerender: { routes: [...sitePaths, '/robots.txt', '/sitemap.xml'] },
  },
})
