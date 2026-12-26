// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'

/** The reads that the event `accounts` makes stale. */
export const staleRoots = [
  'accounts',
  'connections',
  'transactions',
  'statistics',
  'budgets',
  'goals',
  'projects',
  'forecast',
  'contracts',
  'pending',
  'imports',
  'categories',
  'rules',
  'household',
  'invitations',
  'received',
  'applications',
  'ai',
  'conversations',
] as const

const retryAfter = 10_000

/**
 * Keeps the reads of the app current through the server-sent events of the person. The events carry
 * no content, so the reads run again. After a reconnect everything is read again, because the
 * stream has no replay.
 */
export function useLiveEvents() {
  const { $api, $settings } = useNuxtApp()
  const session = useSessionStore()
  const cache = useQueryCache()
  let stream: EventSource | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  let lost = false

  function refresh() {
    void session.reload()
    for (const root of staleRoots) void cache.invalidateQueries({ key: [root] })
  }

  function close() {
    clearTimeout(timer)
    stream?.close()
    stream = null
  }

  function open() {
    close()
    stream = new EventSource(`${$settings.api_url}/v1/events`, { withCredentials: true })
    stream.addEventListener('accounts', refresh)
    stream.onopen = () => {
      if (lost) refresh()
      lost = false
    }
    stream.onerror = () => {
      lost = true
      // The browser reconnects by itself, except after an answer that is not a stream.
      if (stream?.readyState !== EventSource.CLOSED) return
      timer = setTimeout(() => {
        // Ask once, so that an ended session leads to the sign-in page.
        $api
          .GET('/v1/me')
          .catch(() => undefined)
          .finally(() => {
            if (session.me) open()
          })
      }, retryAfter)
    }
  }

  onMounted(() => {
    watch(
      () => session.me?.id,
      (id) => (id ? open() : close()),
      { immediate: true },
    )
  })
  onUnmounted(close)
}
