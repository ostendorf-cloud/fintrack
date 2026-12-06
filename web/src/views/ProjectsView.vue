<script setup lang="ts">
// The projects with their total cost and, when a budget is set, the cost against it.
import { GovueBadge, GovueEmptyState, GovuePage } from '@ostendorf-cloud/govue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'

import { useApi } from '../api/key'
import BudgetMeter from '../components/BudgetMeter.vue'
import LoadState from '../components/LoadState.vue'
import NetCost from '../components/NetCost.vue'
import { routeLocale } from '../router/locale'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'

const { t } = useI18n()
const api = useApi()
const format = useFormat()
const route = useRoute()

const state = useLoad(async () => {
  const page = await api.listProjects({ limit: 500 })
  return { items: page.items, truncated: page.next_cursor !== undefined }
})
</script>

<template>
  <GovuePage width="shell" :title="t('projects.title')" :lead="t('projects.lead')">
    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <GovueEmptyState
        v-if="(state.data.value?.items ?? []).length === 0"
        :title="t('projects.empty.title')"
        :description="t('projects.empty.description')"
      />
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-text">
          <caption class="sr-only">
            {{
              t('projects.title')
            }}
          </caption>
          <thead class="border-b border-border-strong text-sm text-text-muted">
            <tr>
              <th scope="col" class="py-2 pr-4 font-medium">{{ t('projects.columns.name') }}</th>
              <th scope="col" class="py-2 pr-4 text-right font-medium">
                {{ t('projects.columns.cost') }}
              </th>
              <th scope="col" class="py-2 pr-4 text-right font-medium">
                {{ t('projects.columns.budget') }}
              </th>
              <th scope="col" class="py-2 font-medium">{{ t('projects.columns.usage') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="project in state.data.value?.items"
              :key="project.id"
              class="border-b border-border"
            >
              <th scope="row" class="py-3 pr-4 font-medium">
                <RouterLink
                  :to="{ name: 'project', params: { locale: routeLocale(route), id: project.id } }"
                  class="text-accent-text underline"
                >
                  {{ project.name }}
                </RouterLink>
                <GovueBadge v-if="project.archived" class="ml-2">
                  {{ t('projects.archived') }}
                </GovueBadge>
              </th>
              <td class="py-3 pr-4 text-right tabular-nums">
                <NetCost :amount="project.total_cost" :currency="project.currency" />
              </td>
              <td class="py-3 pr-4 text-right tabular-nums">
                <template v-if="project.budget !== null">
                  {{ format.money(project.budget, project.currency) }}
                </template>
                <span v-else class="text-text-muted">{{ t('projects.noBudget') }}</span>
              </td>
              <td class="py-3">
                <BudgetMeter
                  v-if="project.budget !== null"
                  :cost="project.total_cost"
                  :budget="project.budget"
                />
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="state.data.value?.truncated" class="mt-4 text-sm text-text-muted">
          {{ t('projects.truncated') }}
        </p>
      </div>
    </LoadState>
  </GovuePage>
</template>
