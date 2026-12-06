import { createI18n } from 'vue-i18n'

import { de, en } from './locales'

/** The only two locales this app serves. German is the source of truth. */
export const SUPPORTED_LOCALES = ['de', 'en'] as const
export type Locale = (typeof SUPPORTED_LOCALES)[number]
export const DEFAULT_LOCALE: Locale = 'de'

/** createAppI18n builds one vue-i18n instance. English falls back to German for a key
 *  not yet translated, rather than showing the raw key. */
export function createAppI18n(locale: Locale = DEFAULT_LOCALE) {
  return createI18n({
    legacy: false,
    locale,
    fallbackLocale: DEFAULT_LOCALE,
    missingWarn: true,
    fallbackWarn: false,
    messages: { de, en },
  })
}
