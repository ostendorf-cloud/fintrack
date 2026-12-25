// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { formatAmount, formatPercent, isNegative } from '../app/utils/amount'

const plain = (text: string) => text.replace(/\s/g, ' ')

describe('formatAmount', () => {
  it('formats with the currency and the language', () => {
    expect(formatAmount('en-US', '1234.56', 'EUR')).toBe('€1,234.56')
    expect(plain(formatAmount('de-DE', '-1234.5', 'EUR'))).toBe('-1.234,50 €')
  })

  it('keeps every digit of a long amount', () => {
    expect(formatAmount('en-US', '123456789012345.6789', 'EUR')).toBe('€123,456,789,012,345.6789')
    expect(formatAmount('en-US', '9007199254740993.01', 'USD')).toBe('$9,007,199,254,740,993.01')
  })

  it('marks money that came in, and no zero', () => {
    expect(formatAmount('en-US', '12.00', 'EUR', { signed: true })).toBe('+€12.00')
    expect(formatAmount('en-US', '0.00', 'EUR', { signed: true })).toBe('€0.00')
  })

  it('keeps the own digits of a currency without decimals', () => {
    expect(formatAmount('en-US', '1500', 'JPY')).toBe('¥1,500')
  })

  it('shows what it cannot read as it came', () => {
    expect(formatAmount('en-US', 'abc', 'EUR')).toBe('abc EUR')
    expect(formatAmount('en-US', '1.00', 'not a code')).toBe('1.00 not a code')
  })
})

describe('formatPercent and isNegative', () => {
  it('formats a percentage per language', () => {
    expect(formatPercent('en-US', '33.33')).toBe('33.33%')
    expect(plain(formatPercent('de-DE', '50.00'))).toBe('50 %')
  })

  it('knows a negative amount', () => {
    expect(isNegative('-0.01')).toBe(true)
    expect(isNegative('-0.00')).toBe(false)
    expect(isNegative('5')).toBe(false)
  })
})
