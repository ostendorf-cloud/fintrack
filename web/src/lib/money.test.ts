import { describe, expect, it } from 'vitest'

import { shiftMonth, monthRange, currentMonth } from './dates'
import {
  absDecimal,
  addDecimal,
  compareDecimal,
  formatMoney,
  formatPercent,
  isDecimal,
  maxAbs,
  ratio,
  subDecimal,
} from './money'

describe('decimal arithmetic', () => {
  it('adds without a binary float error', () => {
    // 0.1 + 0.2 is 0.30000000000000004 as a Number.
    expect(addDecimal('0.10', '0.20')).toBe('0.30')
  })

  it('keeps digits a Number would lose', () => {
    expect(addDecimal('9007199254740993.01', '0.01')).toBe('9007199254740993.02')
  })

  it('subtracts across zero and keeps the sign', () => {
    expect(subDecimal('100.00', '250.50')).toBe('-150.50')
    expect(subDecimal('5', '5')).toBe('0.00')
  })

  it('compares and takes absolute values', () => {
    expect(compareDecimal('-2.00', '1.50')).toBeLessThan(0)
    expect(compareDecimal('3.10', '3.1')).toBe(0)
    expect(absDecimal('-12.50')).toBe('12.50')
    expect(maxAbs(['-7.25', '3.00'])).toBe('7.25')
    expect(maxAbs([])).toBe('0.00')
  })

  it('validates decimal strings', () => {
    expect(isDecimal('-12.50')).toBe(true)
    expect(isDecimal('12,50')).toBe(false)
    expect(isDecimal('1e3')).toBe(false)
    expect(() => addDecimal('x', '1')).toThrow(RangeError)
  })

  it('builds a bar fraction in thousandths and clamps it', () => {
    expect(ratio('250.00', '1000.00')).toBe(0.25)
    expect(ratio('2000.00', '1000.00')).toBe(1)
    expect(ratio('5.00', '0.00')).toBe(0)
  })
})

describe('formatting', () => {
  it('shows the exact digits of a large amount', () => {
    expect(formatMoney('9007199254740993.01', 'EUR', 'en')).toBe('€9,007,199,254,740,993.01')
  })

  it('formats per locale', () => {
    expect(formatMoney('-1234.50', 'EUR', 'de')).toBe('-1.234,50 €')
  })

  it('renders a percentage string without scaling it', () => {
    expect(formatPercent('50.00', 'en')).toContain('50')
    expect(formatPercent('50.00', 'en')).not.toContain('5,000')
  })
})

describe('months', () => {
  it('shifts across a year boundary', () => {
    expect(shiftMonth('2026-01', -1)).toBe('2025-12')
    expect(shiftMonth('2026-12', 1)).toBe('2027-01')
    expect(shiftMonth('2026-12', -5)).toBe('2026-07')
  })

  it('knows the last day of a month', () => {
    expect(monthRange('2024-02')).toEqual({ from: '2024-02-01', to: '2024-02-29' })
    expect(monthRange('2026-12').to).toBe('2026-12-31')
  })

  it('reads the current month from a date', () => {
    expect(currentMonth(new Date(2026, 11, 6))).toBe('2026-12')
  })
})
