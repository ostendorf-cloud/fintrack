<script setup lang="ts">
// The provider connections with their status. The API reports an active connection as
// expiring once its consent ends within 14 days. The view shows the days left for an
// expiring connection and a warning for an expiring or expired one.
import { GovueBadge, GovueEmptyState, GovuePage } from '@ostendorf-cloud/govue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import type { ProviderConnection } from '../api/types'
import LoadState from '../components/LoadState.vue'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'

const DAY_MS = 86_400_000

const { t } = useI18n()
const api = useApi()
const format = useFormat()

/** The connection list was longer than the 500 rows read. */
const listCut = ref(false)

const state = useLoad(async (): Promise<ProviderConnection[]> => {
  const page = await api.listConnections({ limit: 500 })
  listCut.value = page.next_cursor !== undefined
  return page.items
})

const rows = computed(() => state.data.value ?? [])

/** daysLeft is the whole days until the consent ends, rounded up, never below zero. */
function daysLeft(connection: ProviderConnection): number | undefined {
  if (connection.consent_expires_at === null) {
    return undefined
  }
  const left = Date.parse(connection.consent_expires_at) - Date.now()
  return Math.max(0, Math.ceil(left / DAY_MS))
}

function consentText(connection: ProviderConnection): string | undefined {
  if (connection.consent_expires_at === null) {
    return undefined
  }
  if (connection.status === 'expiring') {
    const days = daysLeft(connection) ?? 0
    return t('connections.expiringIn', { days }, days)
  }
  const date = format.date(connection.consent_expires_at.slice(0, 10))
  if (connection.status === 'expired') {
    return t('connections.expiredOn', { date })
  }
  return t('connections.validUntil', { date })
}

const warns = (connection: ProviderConnection) =>
  connection.status === 'expiring' || connection.status === 'expired'
</script>

<template>
  <GovuePage width="shell" :title="t('connections.title')" :lead="t('connections.lead')">
    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <GovueEmptyState
        v-if="rows.length === 0"
        :title="t('connections.empty.title')"
        :description="t('connections.empty.description')"
      />
      <template v-else>
        <div class="overflow-x-auto">
          <table class="w-full text-left text-text">
            <caption class="sr-only">
              {{
                t('connections.title')
              }}
            </caption>
            <thead class="border-b border-border-strong text-sm text-text-muted">
              <tr>
                <th scope="col" class="py-2 pr-4 font-medium">
                  {{ t('connections.columns.name') }}
                </th>
                <th scope="col" class="py-2 pr-4 font-medium">
                  {{ t('connections.columns.kind') }}
                </th>
                <th scope="col" class="py-2 font-medium">{{ t('connections.columns.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.id" class="border-b border-border">
                <th scope="row" class="py-3 pr-4 font-medium">{{ row.name }}</th>
                <td class="py-3 pr-4">{{ t(`connections.kind.${row.kind}`) }}</td>
                <td class="py-3">
                  <GovueBadge>{{ t(`connections.status.${row.status}`) }}</GovueBadge>
                  <span
                    v-if="consentText(row)"
                    class="mt-1 block text-sm"
                    :class="warns(row) ? 'font-medium text-danger-text' : 'text-text-muted'"
                  >
                    {{ consentText(row) }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="listCut" class="mt-4 text-sm text-text-muted">
          {{ t('connections.listCut') }}
        </p>
      </template>
    </LoadState>
  </GovuePage>
</template>
