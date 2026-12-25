// SPDX-License-Identifier: Elastic-2.0

// Days and IBANs in the forms of an account.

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
