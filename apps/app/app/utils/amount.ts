// SPDX-License-Identifier: Elastic-2.0

// Amounts and percentages arrive as decimal strings. `Intl.NumberFormat` reads such a string
// exactly, so nothing here turns money into a floating point number.

const decimal = /^-?\d+(\.\d+)?$/

/** True for an amount below zero. `-0.00` is not below zero. */
export function isNegative(value: string): boolean {
  return value.startsWith('-') && /[1-9]/.test(value)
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

/** A percentage given as a decimal string, for example `33.33`. */
export function formatPercent(locale: string, value: string): string {
  if (!decimal.test(value)) return value
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit: 'percent',
    maximumFractionDigits: 2,
  }).format(exact(value))
}
