import { useI18n } from 'vue-i18n'

import { formatDate, formatMonth } from './dates'
import { formatMoney, formatPercent } from './money'

/** useFormat binds the money, percent and date formatters to the active language. */
export function useFormat() {
  const { locale } = useI18n()
  return {
    money: (amount: string, currency: string) => formatMoney(amount, currency, locale.value),
    percent: (value: string) => formatPercent(value, locale.value),
    date: (day: string) => formatDate(day, locale.value),
    month: (month: string, style: 'long' | 'short' = 'long') =>
      formatMonth(month, locale.value, style),
  }
}
