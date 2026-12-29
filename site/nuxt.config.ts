import tailwindcss from '@tailwindcss/vite'
import { version } from '../package.json' with { type: 'json' }

import { sitePaths } from './shared/sitePaths'

const isOWHome = process.env.NUXT_PUBLIC_SITE_URL?.replace(/\/$/, '') === 'https://owhome.github.io'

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
    public: {
      metrikaId: isOWHome ? '116204977' : '',
      privacyOperator: isOWHome ? 'Кирилл (PerchikKirill)' : '',
      privacyEmail: isOWHome ? 'kiriil.lapshin2022@gmail.com' : '',
      siteUrl: '',
      downloadUrl: '',
      version,
      interactivePreview: true,
    },
  },
  nitro: {
    prerender: { routes: [...sitePaths, '/robots.txt', '/sitemap.xml'] },
  },
})
