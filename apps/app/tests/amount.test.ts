// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { amountInput, formatAmount, formatPercent, isNegative, parseEnteredAmount } from '../app/utils/amount'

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

describe('parseEnteredAmount', () => {
  it.each([
    ['de-DE', '12,50', '12.50'],
    ['de-DE', '1.234,56', '1234.56'],
    ['de-DE', '1.234', '1234'],
    ['de-DE', '12.50', '12.50'],
    ['de-DE', '1.234.567', '1234567'],
    ['de-DE', '1,234', '1.234'],
    ['en-US', '1,234.56', '1234.56'],
    ['en-US', '1,234', '1234'],
    ['en-US', '12,50', '12.50'],
    ['en-US', ' 1 000 ', '1000'],
    ['en-US', '007', '7'],
    ['en-US', '0.0001', '0.0001'],
    ['en-US', '999999999999999.9999', '999999999999999.9999'],
  ])('reads %s %s', (locale, input, want) => {
    expect(parseEnteredAmount(locale, input)).toBe(want)
  })

  it.each(['', 'abc', '12,', ',5', '1,2,3', '1.23,45.6', '12.34567', '1000000000000000', '-5', '1e3'])(
    'refuses %s',
    (input) => {
      expect(parseEnteredAmount('en-US', input)).toBeNull()
    },
  )

  it('takes a minus sign where a debt is possible', () => {
    expect(parseEnteredAmount('de-DE', '-35,50', { negative: true })).toBe('-35.50')
    expect(parseEnteredAmount('de-DE', '−1', { negative: true })).toBe('-1')
    expect(parseEnteredAmount('de-DE', '-0', { negative: true })).toBe('0')
  })
})

describe('amountInput', () => {
  it('writes a stored amount as it is typed', () => {
    expect(amountInput('de-DE', '-12.3400')).toBe('12,34')
    expect(amountInput('en-US', '5.0000')).toBe('5.00')
    expect(amountInput('en-US', '0.1234')).toBe('0.1234')
  })

  it('is read back as the same amount', () => {
    for (const locale of ['de-DE', 'en-US']) {
      expect(parseEnteredAmount(locale, amountInput(locale, '1.2350'))).toBe('1.235')
    }
  })
})
