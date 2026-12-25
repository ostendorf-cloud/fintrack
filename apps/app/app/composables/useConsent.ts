// SPDX-License-Identifier: Elastic-2.0

import type { Language } from '@fintrack/api-client'

/** Starts the consent of a connection and leaves for the page of the bank. */
export function useConsent() {
  const { locale, t } = useI18n()
  const notify = useNotify()
  const { authorizeConnection } = useMutations()

  async function start(id: string) {
    try {
      const { authorization_url } = await authorizeConnection.mutateAsync({
        id,
        locale: locale.value as Language,
      })
      const target = safeLink(authorization_url)
      if (target) window.location.assign(target)
      else notify.success(t('banks.connections.noAddress'))
    } catch (error) {
      notify.failure(error)
    }
  }

  return { start, busy: authorizeConnection.isLoading }
}
