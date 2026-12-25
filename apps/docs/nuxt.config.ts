// SPDX-License-Identifier: Elastic-2.0

import { legalUrls, siteUrl } from './site'

// The base path of the site, without a trailing slash. The theme writes the address of the logo as
// it finds it, so the address carries the base path. The image build sets a placeholder for it,
// which the file server replaces when it starts. The favicon link uses it too.
const basePath = (process.env.NUXT_APP_BASE_URL ?? '').replace(/\/+$/, '')

// The documentation site of fintrack. It extends the duxt layer and reads its pages from the
// docs folder at the root of the repository. The API reference comes from api/openapi.yaml.
export default defineNuxtConfig({
  appConfig: {
    duxt: { logo: { src: `${basePath}/wordmark.svg`, srcDark: `${basePath}/wordmark-dark.svg` } },
  },

  compatibilityDate: '2026-12-01',
  extends: ['@kirchdev/duxt', '@kirchdev/duxt-api-reference'],
  modules: ['@nuxt/eslint'],
  devtools: { enabled: false },
  telemetry: false,

  // The preview picture of a page is 1200 by 630 pixels, the size that link previews ask for.
  ogImage: { defaults: { width: 1200, height: 630 } },

  // The brand tokens, loaded after the layer.
  css: ['~/assets/css/main.css'],

  devServer: {
    host: '127.0.0.1',
    port: 3100,
  },

  // The robots module answers /robots.txt at run time only. The image has no server, so the build
  // writes the file from server/routes/robots.txt.ts. The module refuses to generate a robots.txt
  // under a base path and logs an error while the app writes its own, so it is switched off.
  robots: { robotsTxt: false },
  // The root page that leads to a language, the start pages of the languages and robots.txt are
  // written explicitly. static-server compresses nothing when a request arrives, so the build also
  // writes .gz and .br files next to its text files.
  nitro: {
    compressPublicAssets: true,
    prerender: { routes: ['/index.html', '/de-DE/', '/en-US/', '/robots.txt'] },
  },

  // The public settings of the page. The legal links are placeholders in the image build, and the
  // file server writes the addresses into the HTML (see app/plugins/legal-links.ts).
  runtimeConfig: { public: { legal: legalUrls } },

  // The origin of the site: canonical links, hreflang, the sitemap and llms.txt need it.
  // Both languages have a prefix, /de-DE/ and /en-US/. The site sets no cookie, so the layer's
  // language cookie is off. The root address is a page of its own (server/routes/index.html.ts).
  //
  // The layer ties the default language to the folder of the pages: English is the tree in docs/
  // and German is docs/de/, so English is the default language. It decides x-default and the
  // fallback, and no address, because both languages have a prefix.
  i18n: {
    strategy: 'prefix',
    defaultLocale: 'en-US',
    baseUrl: siteUrl,
    detectBrowserLanguage: false,
  },

  // Icons come from the bundle of the site, never from the Iconify API. The layer names the
  // icons of its own components, and this one is chosen at run time by the language menu.
  icon: {
    // Never fall back to the Iconify API: an icon that is not in the bundle stays empty.
    fallbackToApi: false,
    // The server renders the icons into the pages. The browser uses the bundle only.
    provider: { server: 'server', client: 'none' },
    clientBundle: { icons: ['lucide:globe'] },
  },

  app: {
    head: {
      link: [{ rel: 'icon', type: 'image/svg+xml', href: `${basePath}/favicon.svg` }],
    },
  },
})
