import tailwindcss from '@tailwindcss/vite'

export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',

  devtools: { enabled: false },

  extends: ['@kungal/ui-nuxt'],

  css: ['~/assets/css/main.css'],

  app: {
    head: {
      meta: [
        {
          name: 'theme-color',
          media: '(prefers-color-scheme: light)',
          content: '#f4f4f7'
        },
        {
          name: 'theme-color',
          media: '(prefers-color-scheme: dark)',
          content: '#0a0a0a'
        }
      ],
      link: [
        { rel: 'icon', type: 'image/x-icon', href: '/favicon.ico' },
        {
          rel: 'icon',
          type: 'image/png',
          sizes: '32x32',
          href: '/favicon-32x32.png'
        },
        {
          rel: 'icon',
          type: 'image/png',
          sizes: '16x16',
          href: '/favicon-16x16.png'
        },
        {
          rel: 'apple-touch-icon',
          sizes: '180x180',
          href: '/apple-touch-icon.png'
        },
        { rel: 'manifest', href: '/site.webmanifest' }
      ]
    }
  },

  modules: [
    '@nuxt/eslint',
    '@nuxtjs/i18n',
    '@nuxtjs/color-mode',
    '@pinia/nuxt',
    'pinia-plugin-persistedstate/nuxt',
    'nuxt-schema-org'
  ],

  // The language comes from app/plugins/locale.ts: a site may ask for one with
  // ui_locales, which the module's own detection does not know.
  i18n: {
    strategy: 'no_prefix',
    defaultLocale: 'zh-Hans',
    langDir: 'locales',
    locales: [
      { code: 'zh-Hans', language: 'zh-Hans', file: 'zh-Hans.json' },
      { code: 'en', language: 'en', file: 'en.json' },
      { code: 'ja', language: 'ja', file: 'ja.json' }
    ],
    detectBrowserLanguage: false
  },

  devServer: {
    host: '127.0.0.1',
    port: 9420
  },

  pinia: {
    storesDirs: ['./store/**']
  },

  piniaPluginPersistedstate: {
    cookieOptions: {
      maxAge: 60 * 60 * 24 * 7,
      sameSite: 'strict'
    }
  },

  colorMode: {
    preference: 'system',
    fallback: 'light',
    globalName: '__NEXTMOE_ACCOUNT_COLOR_MODE__',
    componentName: 'ColorScheme',
    classPrefix: 'kun-',
    classSuffix: '-mode',
    storageKey: 'nextmoe-account-color-mode'
  },

  vite: {
    plugins: [tailwindcss()]
  },

  runtimeConfig: {
    apiBaseSsr: process.env.NUXT_API_BASE_SSR || '',
    public: {
      apiBase:
        process.env.KUN_VISUAL_NOVEL_NUXT_PUBLIC_API_BASE ||
        'http://127.0.0.1:9277/api/v1',
      imageCdnBase:
        process.env.KUN_VISUAL_NOVEL_NUXT_PUBLIC_IMAGE_CDN_BASE ||
        'https://image.kungal.iloveren.link'
    }
  }
})
