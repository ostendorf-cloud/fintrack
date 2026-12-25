// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { amountInput, isIban, normalizeIban, parseEnteredAmount, today } from '../app/utils/entry'
import { uploadForm } from '../app/utils/upload'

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

describe('today and IBAN', () => {
  it('is the day of the local clock', () => {
    expect(today(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05')
  })

  it('checks the number of an IBAN', () => {
    expect(isIban(normalizeIban('de89 3704 0044 0532 0130 00'))).toBe(true)
    expect(isIban('DE89370400440532013001')).toBe(false)
    expect(isIban('DE89')).toBe(false)
  })
})

describe('uploadForm', () => {
  it('sends text as it is and everything else as JSON', () => {
    const form = uploadForm(new File(['a'], 'a.csv'), {
      digest: 'abc',
      include: [3],
      keep_mapping: true,
      mapping: undefined,
    })
    expect([...form.keys()]).toEqual(['file', 'digest', 'include', 'keep_mapping'])
    expect(form.get('include')).toBe('[3]')
    expect(form.get('keep_mapping')).toBe('true')
  })
})
