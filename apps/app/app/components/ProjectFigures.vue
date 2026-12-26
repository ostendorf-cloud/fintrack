<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { withoutSign } from '~/utils/budget'
import { budgetLength } from '~/utils/project'

// The period of a project, what it costs per currency and what is left of its budget.
const props = defineProps<{ project: Schemas['Project'] }>()
const { t } = useI18n()
const { money, day } = useFormat()

const period = computed(() => {
  const { starts_on: from, ends_on: to } = props.project
  if (from && to) return t('projects.period.both', { from: day(from), to: day(to) })
  if (from) return t('projects.period.from', { from: day(from) })
  return to ? t('projects.period.to', { to: day(to) }) : ''
})
</script>

<template>
  <div class="flex flex-col gap-2">
    <p v-if="period" class="text-sm text-muted-foreground">{{ period }}</p>
    <p v-if="project.spent.length === 0">{{ t('projects.nothingSpent') }}</p>
    <p v-for="item in project.spent" :key="item.currency">
      <span class="font-semibold tabular-nums">{{ money(item.amount, item.currency) }}</span>
      {{ t('projects.spent') }}
    </p>
    <template v-if="project.budget && project.budget_left !== null">
      <StatisticsBar :length="budgetLength(project)" />
      <p class="font-medium">
        {{
          isNegative(project.budget_left)
            ? t('projects.over', {
                amount: money(withoutSign(project.budget_left), project.budget.currency),
                budget: money(project.budget.amount, project.budget.currency),
              })
            : t('projects.left', {
                amount: money(project.budget_left, project.budget.currency),
                budget: money(project.budget.amount, project.budget.currency),
              })
        }}
      </p>
    </template>
  </div>
</template>
