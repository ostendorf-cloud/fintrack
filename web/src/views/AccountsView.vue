<script setup lang="ts">
// The accounts with their latest balance and the share that enters the statistics. The
// share is a percentage string from the API and is shown as sent, formatted by Intl.
import { GovueBadge, GovueEmptyState, GovuePage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import type { Balance } from '../api/types'
import LoadState from '../components/LoadState.vue'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'

/** Pages to follow per account before the view gives up and shows what it has. */
const MAX_PAGES = 20

const { t } = useI18n()
const api = useApi()
const format = useFormat()

/** latestBalance follows the cursor of one account and keeps the newest as_of. The API
 *  names no order, and an ISO date sorts as text. */
async function latestBalance(id: string): Promise<Balance | undefined> {
  let latest: Balance | undefined
  let cursor: string | undefined
  for (let page = 0; page < MAX_PAGES; page++) {
    const answer = await api.listBalances(id, { cursor })
    for (const balance of answer.items) {
      if (latest === undefined || balance.as_of > latest.as_of) {
        latest = balance
      }
    }
    cursor = answer.next_cursor
    if (cursor === undefined) {
      break
    }
  }
  return latest
}

const state = useLoad(async () => {
  const accounts = (await api.listAccounts({ limit: 500 })).items
  const balances = await Promise.all(accounts.map((account) => latestBalance(account.id)))
  return accounts.map((account, index) => ({ account, balance: balances[index] }))
})

const rows = computed(() => state.data.value ?? [])
</script>

<template>
  <GovuePage width="shell" :title="t('accounts.title')" :lead="t('accounts.lead')">
    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <GovueEmptyState
        v-if="rows.length === 0"
        :title="t('accounts.empty.title')"
        :description="t('accounts.empty.description')"
      />
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-text">
          <caption class="sr-only">
            {{
              t('accounts.title')
            }}
          </caption>
          <thead class="border-b border-border-strong text-sm text-text-muted">
            <tr>
              <th scope="col" class="py-2 pr-4 font-medium">{{ t('accounts.columns.name') }}</th>
              <th scope="col" class="py-2 pr-4 font-medium">{{ t('accounts.columns.kind') }}</th>
              <th scope="col" class="py-2 pr-4 text-right font-medium">
                {{ t('accounts.columns.share') }}
              </th>
              <th scope="col" class="py-2 text-right font-medium">
                {{ t('accounts.columns.balance') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.account.id" class="border-b border-border">
              <th scope="row" class="py-3 pr-4 font-medium">
                {{ row.account.name }}
                <GovueBadge v-if="row.account.archived" class="ml-2">
                  {{ t('accounts.archived') }}
                </GovueBadge>
              </th>
              <td class="py-3 pr-4">{{ t(`accounts.kind.${row.account.kind}`) }}</td>
              <td class="py-3 pr-4 text-right tabular-nums">
                {{ format.percent(row.account.share_percent) }}
              </td>
              <td class="py-3 text-right tabular-nums">
                <template v-if="row.balance">
                  {{ format.money(row.balance.amount, row.balance.currency) }}
                  <span class="block text-sm text-text-muted">
                    {{ t('accounts.asOf', { date: format.date(row.balance.as_of) }) }}
                  </span>
                </template>
                <span v-else class="text-text-muted">{{ t('accounts.noBalance') }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </LoadState>
  </GovuePage>
</template>
