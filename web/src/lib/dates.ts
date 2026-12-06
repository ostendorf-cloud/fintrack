// Calendar helpers on ISO strings. A month is "YYYY-MM", a day is "YYYY-MM-DD". The code
// does its arithmetic on integers and formats in UTC, so a time zone never moves a day.

/** currentMonth is the month of today in the viewer's time zone. */
export function currentMonth(now: Date = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

/** shiftMonth moves a "YYYY-MM" by a number of months. */
export function shiftMonth(month: string, delta: number): string {
  const [year, number] = month.split('-').map(Number) as [number, number]
  const index = year * 12 + (number - 1) + delta
  return `${Math.floor(index / 12)}-${String((index % 12) + 1).padStart(2, '0')}`
}

/** monthRange returns the first and the last day of a month. */
export function monthRange(month: string): { from: string; to: string } {
  const [year, number] = month.split('-').map(Number) as [number, number]
  const last = new Date(Date.UTC(year, number, 0)).getUTCDate()
  return { from: `${month}-01`, to: `${month}-${String(last).padStart(2, '0')}` }
}

/** formatMonth renders "2026-12" as "December 2026" for a locale. */
export function formatMonth(month: string, locale: string, style: 'long' | 'short' = 'long') {
  const [year, number] = month.split('-').map(Number) as [number, number]
  return new Intl.DateTimeFormat(locale, {
    month: style,
    year: style === 'long' ? 'numeric' : '2-digit',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(year, number - 1, 1)))
}

/** formatDate renders "2026-12-06" for a locale. */
export function formatDate(day: string, locale: string): string {
  const [year, month, date] = day.split('-').map(Number) as [number, number, number]
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' }).format(
    new Date(Date.UTC(year, month - 1, date)),
  )
}
