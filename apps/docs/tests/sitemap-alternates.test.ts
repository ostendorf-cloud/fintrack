// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { onlyLocales, pageOf, withAlternates } from '../build/sitemap-alternates.ts'

const locales = ['en-US', 'de-DE']
const o = 'https://__ss_origin__.invalid'

const entry = (loc: string, links = '') => `<url>\n        <loc>${loc}</loc>${links}\n    </url>`

test('pageOf names the page and its language for both prefixes, also with doubled base paths', () => {
  assert.deepEqual(pageOf(`${o}/__ss_base__/__ss_base__/de-DE/guides/x`, locales), {
    key: `${o}/guides/x`,
    locale: 'de-DE',
  })
  assert.deepEqual(pageOf(`${o}/en-US/guides/x`, locales), { key: `${o}/guides/x`, locale: 'en-US' })
  assert.deepEqual(pageOf(`${o}/en-US`, locales), { key: o, locale: 'en-US' })
  assert.deepEqual(pageOf(`${o}/de-DE/`, locales), { key: `${o}/`, locale: 'de-DE' })
})

test('withAlternates gives every address the links of all its languages and x-default', () => {
  const files = new Map([
    ['en', `<urlset>${entry(`${o}/en-US/api/auth`)}${entry(`${o}/en-US/guides/x`)}</urlset>`],
    ['de', `<urlset>${entry(`${o}/de-DE/api/auth`)}</urlset>`],
  ])
  const out = withAlternates(files, locales, 'en-US')
  const english = out.get('en') ?? ''
  assert.match(english, new RegExp(`href="${o}/de-DE/api/auth" hreflang="de-DE"`))
  assert.match(english, new RegExp(`href="${o}/en-US/api/auth" hreflang="x-default"`))
  // A page without a German version has no German link.
  const guide = english.split('</url>')[1] ?? ''
  assert.doesNotMatch(guide, /de-DE/)
  assert.match(out.get('de') ?? '', new RegExp(`href="${o}/en-US/api/auth" hreflang="en-US"`))
})

test('onlyLocales keeps the sitemaps of the languages of the site', () => {
  const sitemap = (name: string) =>
    `\n    <sitemap>\n        <loc>${o}/__sitemap__/${name}.xml</loc>\n    </sitemap>`
  const index = `<sitemapindex>${['en-GB', 'en-US', 'de-DE', 'pt-PT'].map(sitemap).join('')}\n</sitemapindex>`
  const fixed = onlyLocales(index, locales)
  assert.match(fixed, /en-US/)
  assert.match(fixed, /de-DE/)
  assert.doesNotMatch(fixed, /en-GB|pt-PT/)
})

test('pageOf gives an address without a language prefix no language', () => {
  assert.equal(pageOf(`${o}/guides/x`, locales), undefined)
  assert.equal(pageOf(`${o}/`, locales), undefined)
})

test('withAlternates drops addresses without a prefix and those of the other language from a language file', () => {
  const files = new Map([
    [
      '/s/en-US.xml',
      `<urlset>${entry(`${o}/en-US/guides/x`)}${entry(`${o}/guides/x`)}${entry(`${o}/de-DE/guides/x`)}</urlset>`,
    ],
    ['/s/de-DE.xml', `<urlset>${entry(`${o}/de-DE/guides/x`)}</urlset>`],
  ])
  const out = withAlternates(files, locales, 'en-US')
  const english = out.get('/s/en-US.xml') ?? ''
  assert.equal(english.match(/<loc>/g)?.length, 1)
  assert.match(english, new RegExp(`<loc>${o}/en-US/guides/x</loc>`))
  assert.match(english, new RegExp(`href="${o}/de-DE/guides/x" hreflang="de-DE"`))
  const german = out.get('/s/de-DE.xml') ?? ''
  assert.equal(german.match(/<loc>/g)?.length, 1)
})
