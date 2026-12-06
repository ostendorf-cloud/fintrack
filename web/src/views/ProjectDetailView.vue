<script setup lang="ts">
// One project: total cost, budget, what is left of it, and the transactions in it.
import { GovueCard, GovueEmptyState, GovuePage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'

import { useApi } from '../api/key'
import BudgetMeter from '../components/BudgetMeter.vue'
import LoadState from '../components/LoadState.vue'
import NetCost from '../components/NetCost.vue'
import TransactionTable from '../components/TransactionTable.vue'
import { loadLookups } from '../lib/lookups'
import { absDecimal, isNegative, subDecimal } from '../lib/money'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'
import { routeLocale } from '../router/locale'

const { t } = useI18n()
const api = useApi()
const format = useFormat()
const route = useRoute()

const state = useLoad(async () => {
  const id = String(route.params.id)
  const [project, transactions, lookups] = await Promise.all([
    api.getProject(id),
    api.listTransactions({ project_id: id, limit: 500 }),
    loadLookups(api),
  ])
  return {
    project,
    transactions: transactions.items,
    truncated: transactions.next_cursor !== undefined,
    lookups,
  }
})

/** Budget minus cost, both as decimal strings. A negative result means over budget, and
 *  the view then shows the excess without the sign next to a label that says so. A net
 *  credit, a negative cost, spends nothing of the budget. */
const remaining = computed(() => {
  const project = state.data.value?.project
  if (!project || project.budget === null) {
    return null
  }
  const left = subDecimal(project.budget, isNegative(project.total_cost) ? '0' : project.total_cost)
  return { over: isNegative(left), amount: absDecimal(left) }
})
</script>

<template>
  <GovuePage
    width="shell"
    :title="state.data.value?.project.name ?? t('projects.detail.title')"
    :lead="t('projects.detail.lead')"
  >
    <p class="mb-4">
      <RouterLink
        :to="{ name: 'projects', params: { locale: routeLocale(route) } }"
        class="text-accent-text underline"
      >
        {{ t('projects.detail.back') }}
      </RouterLink>
    </p>
    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <div v-if="state.data.value" class="flex flex-col gap-6">
        <GovueCard :title="t('projects.detail.summary')">
          <dl class="grid gap-4 sm:grid-cols-3">
            <div>
              <dt class="text-sm text-text-muted">{{ t('projects.columns.cost') }}</dt>
              <dd class="text-2xl font-semibold tabular-nums text-text">
                <NetCost
                  :amount="state.data.value.project.total_cost"
                  :currency="state.data.value.project.currency"
                />
              </dd>
            </div>
            <div>
              <dt class="text-sm text-text-muted">{{ t('projects.columns.budget') }}</dt>
              <dd class="tabular-nums text-text">
                <template v-if="state.data.value.project.budget !== null">
                  {{
                    format.money(state.data.value.project.budget, state.data.value.project.currency)
                  }}
                </template>
                <template v-else>{{ t('projects.noBudget') }}</template>
              </dd>
            </div>
            <div v-if="remaining">
              <dt class="text-sm text-text-muted">
                {{ remaining.over ? t('projects.detail.overBy') : t('projects.detail.remaining') }}
              </dt>
              <dd class="tabular-nums text-text">
                {{ format.money(remaining.amount, state.data.value.project.currency) }}
              </dd>
            </div>
          </dl>
          <div v-if="state.data.value.project.budget !== null" class="mt-4">
            <BudgetMeter
              :cost="state.data.value.project.total_cost"
              :budget="state.data.value.project.budget"
            />
          </div>
        </GovueCard>

        <GovueCard :title="t('projects.detail.transactions')">
          <GovueEmptyState
            v-if="state.data.value.transactions.length === 0"
            :title="t('projects.detail.emptyTitle')"
            :description="t('projects.detail.emptyDescription')"
            :heading-level="3"
          />
          <TransactionTable
            v-else
            :items="state.data.value.transactions"
            :names="state.data.value.lookups.names"
          />
          <p v-if="state.data.value.truncated" class="mt-4 text-sm text-text-muted">
            {{ t('projects.detail.truncated') }}
          </p>
          <p v-if="state.data.value.lookups.cut" class="mt-4 text-sm text-text-muted">
            {{ t('shared.lookupsCut') }}
          </p>
        </GovueCard>
      </div>
    </LoadState>
  </GovuePage>
</template>
