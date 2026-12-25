// SPDX-License-Identifier: Elastic-2.0

// What a person types into the forms of an account: amounts, days and IBANs. An amount stays a
// decimal string from the input to the API.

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

/** The day where the person is, as `YYYY-MM-DD`. */
export function today(now = new Date()): string {
  const two = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`
}

/** An IBAN without spaces and in capitals. */
export function normalizeIban(input: string): string {
  return input.replace(/\s/g, '').toUpperCase()
}

/** Checks the form and the check number of a normalized IBAN, as the API does. */
export function isIban(iban: string): boolean {
  if (!/^[A-Z]{2}\d{2}[A-Z0-9]{11,30}$/.test(iban)) return false
  let rest = 0
  for (const char of iban.slice(4) + iban.slice(0, 4)) {
    for (const digit of String(parseInt(char, 36))) rest = (rest * 10 + Number(digit)) % 97
  }
  return rest === 1
}
