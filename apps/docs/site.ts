// SPDX-License-Identifier: Elastic-2.0

// The name of the product. app.config.ts and the root page take it from here.
export const productName = 'Cashflut'

// The public address of the documentation site, with its path. Canonical links, hreflang and the
// pages of the sitemap carry it. The image is built once with a placeholder of the file server,
// which writes the real origin and path when the container starts. A build without the variable
// takes the address of the development server.
//
// The sitemap module adds the base path of the site (NUXT_APP_BASE_URL) to this address, and the
// canonical links do not, so the build writes the path twice into the sitemap. The file server
// folds a doubled base path into one.
export const siteUrl = process.env.DOCS_SITE_URL || 'http://localhost:3100'

// The languages of the site, each with its name in itself. Every language has a prefix in its
// address. The first is the default language. app.config.ts names the same two in duxt.locales.
export const siteLocales = ['en-US', 'de-DE'] as const

// The links to the imprint and the privacy policy. The image build sets placeholders. A build for
// development has none, and the footer shows no link.
export const legalUrls = {
  imprint: process.env.IMPRINT_URL ?? '',
  privacyPolicy: process.env.PRIVACY_URL ?? '',
}
