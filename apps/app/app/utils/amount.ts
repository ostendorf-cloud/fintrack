// SPDX-License-Identifier: Elastic-2.0

// Amounts and percentages arrive as decimal strings. `Intl.NumberFormat` reads such a string
// exactly, so nothing here turns money into a floating point number.

const decimal = /^-?\d+(\.\d+)?$/

/** True for an amount below zero. `-0.00` is not below zero. */
export function isNegative(value: string): boolean {
  return value.startsWith('-') && /[1-9]/.test(value)
}

/** True when two decimal strings are the same amount, whatever their scale. */
export function sameAmount(a: string, b: string): boolean {
  const trimmed = (value: string) => (value.includes('.') ? value.replace(/\.?0+$/, '') : value)
  return trimmed(a) === trimmed(b)
}

function exact(value: string): Intl.StringNumericLiteral {
  return value as Intl.StringNumericLiteral
}

/**
 * An amount with its currency. `signed` also marks money that came in with a plus. A value or a
 * currency that cannot be read is shown as it came.
 */
export function formatAmount(
  locale: string,
  value: string,
  currency: string,
  options: { signed?: boolean } = {},
): string {
  const plain = `${value} ${currency}`
  if (!decimal.test(value)) return plain
  try {
    const base: Intl.NumberFormatOptions = { style: 'currency', currency }
    const digits = new Intl.NumberFormat(locale, base).resolvedOptions().maximumFractionDigits ?? 2
    return new Intl.NumberFormat(locale, {
      ...base,
      // The contract allows four decimals. None of them is rounded away.
      maximumFractionDigits: Math.max(digits, 4),
      signDisplay: options.signed ? 'exceptZero' : 'auto',
    }).format(exact(value))
  } catch {
    return plain
  }
}

/** A decimal string as a person of the language types it, without trailing zeros or grouping. */
export function formatDecimal(locale: string, value: string): string {
  if (!decimal.test(value)) return value
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 4, useGrouping: false }).format(exact(value))
}

/** A percentage given as a decimal string, for example `33.33`. */
export function formatPercent(locale: string, value: string): string {
  if (!decimal.test(value)) return value
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit: 'percent',
    maximumFractionDigits: 2,
  }).format(exact(value))
}

/**
 * Reads an amount such as `12,50` or `1.234,56` into the decimal string of the API, or null. The
 * language decides what a single separator before three digits means.
 */
export function parseEnteredAmount(
  locale: string,
  input: string,
  options: { negative?: boolean } = {},
): string | null {
  let text = input.replace(/\s/g, '')
  let sign = ''
  if (options.negative && /^[-−]/.test(text)) {
    sign = '-'
    text = text.slice(1)
  }
  if (!/^\d([\d.,]*\d)?$/.test(text)) return null

  const separators = text.match(/[.,]/g) ?? []
  const last = separators.at(-1)
  let decimalSeparator = ''
  if (last) {
    const mixed = new Set(separators).size > 1
    const single = separators.length === 1
    const groups = /^[1-9]\d{0,2}[.,]\d{3}$/.test(text)
    if (mixed || (single && (last === decimalMark(locale) || !groups))) decimalSeparator = last
  }

  const at = decimalSeparator ? text.lastIndexOf(decimalSeparator) : text.length
  const whole = text.slice(0, at)
  const fraction = text.slice(at + 1)
  // What is left of the decimal separator is one number or groups of three digits.
  if (!/^(\d+|\d{1,3}(\.\d{3})+|\d{1,3}(,\d{3})+)$/.test(whole)) return null
  if (decimalSeparator && whole.includes(decimalSeparator)) return null

  const digits = whole.replace(/[.,]/g, '').replace(/^0+(?=\d)/, '')
  if (digits.length > 15 || fraction.length > 4) return null
  const value = fraction ? `${digits}.${fraction}` : digits
  return /[1-9]/.test(value) ? sign + value : value
}

function decimalMark(locale: string): string {
  return (
    new Intl.NumberFormat(locale).formatToParts(1.5).find((part) => part.type === 'decimal')?.value ?? '.'
  )
}

/** A stored amount as it is typed: without its sign, with two decimals or more. */
export function amountInput(locale: string, value: string): string {
  const [whole = '0', fraction = ''] = value.replace(/^-/, '').split('.')
  return `${whole}${decimalMark(locale)}${fraction.replace(/0+$/, '').padEnd(2, '0')}`
}
