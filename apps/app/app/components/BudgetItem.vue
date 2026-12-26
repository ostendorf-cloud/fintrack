<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { budgetSpending, budgetStateKey, isSomething, spentLength, withoutSign } from '~/utils/budget'

// One budget with what is spent of it, in the list of its period.
const props = defineProps<{ budget: Schemas['Budget'] }>()
const emit = defineEmits<{ change: []; remove: [] }>()
const { t } = useI18n()
const { money } = useFormat()
const { name } = useCategories()
const session = useSessionStore()

const spending = computed(() => budgetSpending(props.budget, session.household?.id))
const { list } = useStatisticsLinks(() => spending.value.choice)

const title = computed(() => name(props.budget.category_id))
const amount = (value: string) => money(value, props.budget.currency)
const nameId = useId()
</script>

<template>
  <li class="flex flex-col gap-2 p-4" :aria-labelledby="nameId">
    <div class="flex flex-wrap items-baseline justify-between gap-x-4">
      <h3 :id="nameId" class="min-w-0 font-medium break-words">{{ title }}</h3>
      <UiBadge
        :variant="
          budget.state === 'over' ? 'destructive' : budget.state === 'tight' ? 'default' : 'secondary'
        "
      >
        {{ t(budgetStateKey(budget.state)) }}
      </UiBadge>
    </div>
    <p class="flex flex-wrap items-center gap-x-1">
      <StatisticsAmount
        :to="list(spending.filter)"
        :label="t('budgets.open', { name: title, amount: amount(budget.spent) })"
      >
        <span class="font-semibold">{{ amount(budget.spent) }}</span>
      </StatisticsAmount>
      <span>{{ t('budgets.spentOf', { amount: amount(budget.available) }) }}</span>
    </p>
    <StatisticsBar :length="spentLength(budget)" />
    <p class="font-medium">
      {{
        isNegative(budget.left)
          ? t('budgets.overBy', { amount: amount(withoutSign(budget.left)) })
          : t('budgets.left', { amount: amount(budget.left) })
      }}
    </p>
    <p v-if="isSomething(budget.carried)" class="text-sm text-muted-foreground">
      {{ t('budgets.carried', { amount: amount(budget.carried) }) }}
    </p>
    <p class="text-sm text-muted-foreground">
      {{
        budget.expected === null
          ? t(`budgets.noExpectation.${budget.period}`)
          : t(`budgets.expected.${budget.period}`, { amount: amount(budget.expected) })
      }}
    </p>
    <div class="flex flex-wrap gap-2">
      <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('change')">
        {{ t('budgets.change') }}
        <span class="sr-only">{{ title }}</span>
      </UiButton>
      <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('remove')">
        {{ t('budgets.delete.action') }}
        <span class="sr-only">{{ title }}</span>
      </UiButton>
    </div>
  </li>
</template>
