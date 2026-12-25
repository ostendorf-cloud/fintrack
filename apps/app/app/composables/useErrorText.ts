// SPDX-License-Identifier: Elastic-2.0

/** The text of a failed request in the active language. */
export function useErrorText() {
  const { t } = useI18n()
  const { dateTime } = useFormat()
  return (error: unknown): string => {
    const { key, retryAt } = errorMessage(error)
    return retryAt ? t(key, { time: dateTime(retryAt) }) : t(key)
  }
}
