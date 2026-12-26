// SPDX-License-Identifier: Elastic-2.0

/** Amounts, percentages, days and times through `Intl` with the active locale. */
export function useFormat() {
  const { locale } = useI18n()

  const money = (value: string, currency: string) => formatAmount(locale.value, value, currency)
  const signedMoney = (value: string, currency: string) =>
    formatAmount(locale.value, value, currency, { signed: true })
  const percent = (value: string) => formatPercent(locale.value, value)
  const decimal = (value: string) => formatDecimal(locale.value, value)

  /** A day without a time, such as a booking date. It is the same day in every time zone. */
  function day(value: string): string {
    return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeZone: 'UTC' }).format(
      new Date(`${value}T00:00:00Z`),
    )
  }

  function dateTime(value: string): string {
    return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(
      new Date(value),
    )
  }

  function country(code: string): string {
    try {
      return new Intl.DisplayNames(locale.value, { type: 'region' }).of(code) ?? code
    } catch {
      return code
    }
  }

  /** A month given as `YYYY-MM`, such as June 2026, or short as Jun 26. */
  function monthName(value: string, style: 'long' | 'short' = 'long'): string {
    return new Intl.DateTimeFormat(locale.value, {
      month: style,
      year: style === 'long' ? 'numeric' : '2-digit',
      timeZone: 'UTC',
    }).format(new Date(`${value}-01T00:00:00Z`))
  }

  /** The number at a tick of a chart, which the scale of the chart makes. */
  const tick = (value: number) => new Intl.NumberFormat(locale.value, { notation: 'compact' }).format(value)

  /** A whole number, such as a count of tokens. */
  const count = (value: number) => new Intl.NumberFormat(locale.value).format(value)

  return { count, money, signedMoney, percent, decimal, day, dateTime, country, monthName, tick }
}

/** The current time, renewed every 15 seconds, so that a limit ends on the screen too. */
export function useNow() {
  const now = ref(Date.now())
  let timer: ReturnType<typeof setInterval> | undefined
  onMounted(() => {
    timer = setInterval(() => (now.value = Date.now()), 15_000)
  })
  onUnmounted(() => clearInterval(timer))
  return now
}
