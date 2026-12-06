<script setup lang="ts">
// The tax flagged transactions of one year, the sum per currency and the CSV export. The
// export is text/csv, so the browser fetches it through a plain link with the session
// cookie, not through the JSON client.
import { GovueEmptyState, GovueField, GovuePage, GovueSelect } from '@ostendorf-cloud/govue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import LoadState from '../components/LoadState.vue'
import TransactionTable from '../components/TransactionTable.vue'
import { loadLookups } from '../lib/lookups'
import { addDecimal } from '../lib/money'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'

/** How many years back the selector reaches. */
const YEARS = 6

const { t } = useI18n()
const api = useApi()
const format = useFormat()

const thisYear = new Date().getFullYear()
const year = ref(String(thisYear))
const yearOptions = Array.from({ length: YEARS }, (_, i) => {
  const value = String(thisYear - i)
  return { value, label: value }
})

const state = useLoad(async () => {
  const requested = Number(year.value)
  const [page, lookups] = await Promise.all([
    api.taxTransactions(requested, { limit: 500 }),
    loadLookups(api),
  ])
  return { items: page.items, truncated: page.next_cursor !== undefined, lookups }
})

watch(year, () => void state.reload())

/** Totals per currency. The sum runs on scaled BigInt, see lib/money. */
const totals = computed(() => {
  const sums = new Map<string, string>()
  for (const item of state.data.value?.items ?? []) {
    sums.set(item.currency, addDecimal(sums.get(item.currency) ?? '0', item.amount))
  }
  return [...sums].map(([currency, amount]) => ({ currency, amount }))
})

const exportUrl = computed(() => api.taxExportUrl(Number(year.value)))
</script>

<template>
  <GovuePage width="shell" :title="t('tax.title')" :lead="t('tax.lead')">
    <div class="mb-6 flex flex-wrap items-end gap-4">
      <GovueField :label="t('tax.year')" class="w-40">
        <GovueSelect v-model="year" :options="yearOptions" />
      </GovueField>
      <a
        :href="exportUrl"
        download
        class="inline-flex min-h-11 items-center justify-center rounded-md border border-border-strong bg-surface px-4 text-base font-medium text-text transition-colors hover:bg-surface-hover"
      >
        {{ t('tax.download', { year }) }}
      </a>
    </div>

    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <template v-if="state.data.value">
        <GovueEmptyState
          v-if="state.data.value.items.length === 0"
          :title="t('tax.empty.title', { year })"
          :description="t('tax.empty.description')"
        />
        <template v-else>
          <dl v-if="!state.data.value.truncated" class="mb-4 flex flex-wrap gap-x-8 gap-y-2">
            <div v-for="total in totals" :key="total.currency">
              <dt class="text-sm text-text-muted">
                {{ t('tax.total', { currency: total.currency }) }}
              </dt>
              <dd class="text-xl font-semibold tabular-nums text-text">
                {{ format.money(total.amount, total.currency) }}
              </dd>
            </div>
          </dl>
          <p v-if="state.data.value.truncated" class="mb-4 text-sm text-text-muted">
            {{ t('tax.truncated') }}
          </p>
          <p v-if="state.data.value.lookups.cut" class="mb-4 text-sm text-text-muted">
            {{ t('shared.lookupsCut') }}
          </p>
          <TransactionTable
            :items="state.data.value.items"
            :names="state.data.value.lookups.names"
          />
        </template>
      </template>
    </LoadState>
  </GovuePage>
</template>
