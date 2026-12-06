<script setup lang="ts">
// The dashboard: the leftover of one month as the headline figure, the trend over the
// last six months and the spending by category of the month. Every figure comes from
// /stats and already counts only the share percent of each account.
import { GovueButton, GovueCard, GovueEmptyState, GovuePage } from '@ostendorf-cloud/govue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import CategoryBars from '../components/CategoryBars.vue'
import LoadState from '../components/LoadState.vue'
import NetCost from '../components/NetCost.vue'
import TrendChart from '../components/TrendChart.vue'
import { currentMonth, monthRange, shiftMonth } from '../lib/dates'
import { isNegative } from '../lib/money'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'

const TREND_MONTHS = 6

const { t } = useI18n()
const api = useApi()
const format = useFormat()

const month = ref(currentMonth())
const isCurrent = computed(() => month.value === currentMonth())

const state = useLoad(async () => {
  const requested = month.value
  const range = monthRange(requested)
  const [leftover, trend, spending, categories] = await Promise.all([
    api.leftover(requested),
    api.trend(shiftMonth(requested, 1 - TREND_MONTHS), requested),
    api.categorySpending(range.from, range.to),
    api.listCategories({ limit: 500 }),
  ])
  return {
    leftover,
    trend: trend.items,
    spending: spending.items,
    categories: categories.items,
    categoriesCut: categories.next_cursor !== undefined,
  }
})

watch(month, () => void state.reload())

const bars = computed(() => {
  const names = new Map(state.data.value?.categories.map((c) => [c.id, c.name]))
  return (state.data.value?.spending ?? []).map((row) => ({
    key: row.category_id,
    label: names.get(row.category_id) ?? t('dashboard.uncategorized'),
    amount: row.amount,
    currency: row.currency,
  }))
})
</script>

<template>
  <GovuePage width="shell" :title="t('dashboard.title')" :lead="t('dashboard.lead')">
    <nav class="mb-6 flex items-center gap-2" :aria-label="t('dashboard.month.label')">
      <GovueButton variant="secondary" @click="month = shiftMonth(month, -1)">
        {{ t('dashboard.month.previous') }}
      </GovueButton>
      <span class="min-w-40 text-center font-medium text-text" aria-live="polite">
        {{ format.month(month) }}
      </span>
      <GovueButton variant="secondary" :disabled="isCurrent" @click="month = shiftMonth(month, 1)">
        {{ t('dashboard.month.next') }}
      </GovueButton>
    </nav>

    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <div v-if="state.data.value" class="flex flex-col gap-6">
        <GovueCard :title="t('dashboard.leftover.title', { month: format.month(month) })">
          <p
            class="text-5xl font-semibold tabular-nums text-text"
            :data-negative="isNegative(state.data.value.leftover.leftover) || undefined"
          >
            {{
              format.money(state.data.value.leftover.leftover, state.data.value.leftover.currency)
            }}
          </p>
          <p class="mt-1 text-sm text-text-muted">{{ t('dashboard.leftover.formula') }}</p>
          <dl class="mt-4 grid gap-4 sm:grid-cols-3">
            <div>
              <dt class="text-sm text-text-muted">{{ t('dashboard.income') }}</dt>
              <dd class="tabular-nums text-text">
                {{
                  format.money(state.data.value.leftover.income, state.data.value.leftover.currency)
                }}
              </dd>
            </div>
            <div>
              <dt class="text-sm text-text-muted">{{ t('dashboard.fixedCosts') }}</dt>
              <dd class="tabular-nums text-text">
                <NetCost
                  :amount="state.data.value.leftover.fixed_costs"
                  :currency="state.data.value.leftover.currency"
                />
              </dd>
            </div>
            <div>
              <dt class="text-sm text-text-muted">{{ t('dashboard.spent') }}</dt>
              <dd class="tabular-nums text-text">
                <NetCost
                  :amount="state.data.value.leftover.spent"
                  :currency="state.data.value.leftover.currency"
                />
              </dd>
            </div>
          </dl>
        </GovueCard>

        <div class="grid gap-6 lg:grid-cols-2">
          <GovueCard :title="t('dashboard.trend.title')">
            <TrendChart
              v-if="state.data.value.trend.length > 0"
              :items="state.data.value.trend"
              :label="t('dashboard.trend.title')"
            />
            <GovueEmptyState
              v-else
              :title="t('dashboard.trend.empty')"
              :description="t('dashboard.emptyHint')"
              :heading-level="3"
            />
          </GovueCard>

          <GovueCard :title="t('dashboard.categories.title')">
            <CategoryBars
              v-if="bars.length > 0"
              :items="bars"
              :label="t('dashboard.categories.title')"
            />
            <GovueEmptyState
              v-else
              :title="t('dashboard.categories.empty')"
              :description="t('dashboard.emptyHint')"
              :heading-level="3"
            />
            <p v-if="state.data.value.categoriesCut" class="mt-4 text-sm text-text-muted">
              {{ t('shared.lookupsCut') }}
            </p>
          </GovueCard>
        </div>
      </div>
    </LoadState>
  </GovuePage>
</template>
