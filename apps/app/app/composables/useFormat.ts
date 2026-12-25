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

  return { money, signedMoney, percent, decimal, day, dateTime, country }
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
