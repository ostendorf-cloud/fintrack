// Decimal safe money helpers. The API sends every amount as a decimal string such as
// "-12.50". Nothing here turns an amount into a JavaScript number.
//
// - Display goes through Intl.NumberFormat, which parses a numeric string as an exact
//   decimal (ECMA-402 NumberFormat v3), so no binary float sits in between.
// - Sums, differences and comparisons run on BigInt scaled by SCALE decimal digits.
// - A ratio for a bar length is the one place a Number appears, and it is a pixel
//   fraction made from two BigInts, never an amount.

/** Digits after the decimal point that the BigInt form keeps. The API uses at most
 *  two for money, four for a share, so six is safe. */
const SCALE = 6
const UNIT = 10n ** BigInt(SCALE)

const DECIMAL = /^([+-])?(\d+)(?:\.(\d+))?$/

/** isDecimal reports whether text is a plain decimal string with at most SCALE digits. */
export function isDecimal(text: string): boolean {
  const match = DECIMAL.exec(text)
  return match !== null && (match[3] ?? '').length <= SCALE
}

/** toScaled parses a decimal string into an exact BigInt scaled by 10^6. */
export function toScaled(text: string): bigint {
  const match = DECIMAL.exec(text.trim())
  if (match === null || (match[3] ?? '').length > SCALE) {
    throw new RangeError(`not a decimal string: ${text}`)
  }
  const whole = BigInt(match[2] ?? '0') * UNIT
  const fraction = BigInt((match[3] ?? '').padEnd(SCALE, '0') || '0')
  const value = whole + fraction
  return match[1] === '-' ? -value : value
}

/** fromScaled writes a scaled BigInt back as a decimal string with two to six digits. */
export function fromScaled(value: bigint): string {
  const negative = value < 0n
  const abs = negative ? -value : value
  const whole = abs / UNIT
  let fraction = (abs % UNIT).toString().padStart(SCALE, '0')
  // Keep two digits at least, drop trailing zeros beyond them.
  fraction = fraction.replace(/0+$/, '').padEnd(2, '0')
  return `${negative && abs !== 0n ? '-' : ''}${whole}.${fraction}`
}

export function addDecimal(a: string, b: string): string {
  return fromScaled(toScaled(a) + toScaled(b))
}

export function subDecimal(a: string, b: string): string {
  return fromScaled(toScaled(a) - toScaled(b))
}

/** compareDecimal returns a negative, zero or positive number like Array.sort wants. */
export function compareDecimal(a: string, b: string): number {
  const x = toScaled(a)
  const y = toScaled(b)
  return x < y ? -1 : x > y ? 1 : 0
}

export function isNegative(amount: string): boolean {
  return toScaled(amount) < 0n
}

/** absDecimal drops the sign of an amount. */
export function absDecimal(amount: string): string {
  const value = toScaled(amount)
  return fromScaled(value < 0n ? -value : value)
}

/**
 * ratio returns part / whole as a fraction between 0 and 1, rounded to a thousandth.
 * Both sides are decimal strings. The division runs on BigInt, only the thousandths
 * result, a small integer, becomes a Number. A zero whole gives 0.
 */
export function ratio(part: string, whole: string): number {
  const denominator = toScaled(whole)
  if (denominator === 0n) {
    return 0
  }
  const numerator = toScaled(part)
  const thousandths = (numerator * 1000n) / denominator
  const clamped = thousandths < 0n ? 0n : thousandths > 1000n ? 1000n : thousandths
  return Number(clamped) / 1000
}

/** signedRatio is like ratio but keeps the sign, for a scale that spans zero. */
export function signedRatio(part: string, whole: string): number {
  const denominator = toScaled(whole)
  if (denominator === 0n) {
    return 0
  }
  const thousandths = (toScaled(part) * 1000n) / denominator
  const clamped = thousandths < -1000n ? -1000n : thousandths > 1000n ? 1000n : thousandths
  return Number(clamped) / 1000
}

/** maxAbs returns the largest absolute amount of a list, "0.00" for an empty one. */
export function maxAbs(amounts: string[]): string {
  let best = 0n
  for (const amount of amounts) {
    const value = toScaled(amount)
    const abs = value < 0n ? -value : value
    if (abs > best) {
      best = abs
    }
  }
  return fromScaled(best)
}

// Intl accepts a numeric string at runtime. The TypeScript signature only names the
// number and bigint overloads, so the string goes through a narrow cast.
type DecimalInput = Parameters<Intl.NumberFormat['format']>[0]

/** formatMoney renders an amount with its ISO 4217 currency for a locale. The string
 *  goes to Intl as is, so the digits shown are the digits the API sent. */
export function formatMoney(amount: string, currency: string, locale: string): string {
  return new Intl.NumberFormat(locale, { style: 'currency', currency }).format(
    amount as unknown as DecimalInput,
  )
}

/** formatPercent renders a percentage string such as "50.00" as "50 %" or "50%". The
 *  unit style does not scale the value, unlike the percent style. */
export function formatPercent(percent: string, locale: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit: 'percent',
    maximumFractionDigits: 2,
  }).format(percent as unknown as DecimalInput)
}
