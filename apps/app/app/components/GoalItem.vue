<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { goalStateKey, savedLength } from '~/utils/goal'

// One goal with what of it is saved.
const props = defineProps<{ goal: Schemas['Goal'] }>()
const emit = defineEmits<{ change: []; remove: [] }>()
const { t } = useI18n()
const { money, day } = useFormat()

const amount = (value: string) => money(value, props.goal.currency)
const nameId = useId()
</script>

<template>
  <li class="flex flex-col gap-2 p-4" :aria-labelledby="nameId">
    <div class="flex flex-wrap items-baseline justify-between gap-x-4">
      <h2 :id="nameId" class="min-w-0 font-medium break-words">{{ goal.name }}</h2>
      <UiBadge :variant="goal.state === 'overdue' || goal.state === 'unlinked' ? 'destructive' : 'secondary'">
        {{ t(goalStateKey(goal.state)) }}
      </UiBadge>
    </div>
    <template v-if="goal.saved !== null">
      <p>
        <span class="font-semibold">{{ amount(goal.saved) }}</span>
        {{ t('goals.savedOf', { amount: amount(goal.amount) }) }}
      </p>
      <StatisticsBar :length="savedLength(goal)" />
    </template>
    <template v-else>
      <p>{{ t('goals.target', { amount: amount(goal.amount) }) }}</p>
      <p class="text-sm">
        {{ goal.state === 'unlinked' ? t('goals.accountGone') : t('goals.balanceUnknown') }}
      </p>
    </template>
    <p v-if="goal.due_on" class="text-sm text-muted-foreground">
      {{ t('goals.dueOn', { date: day(goal.due_on) }) }}
    </p>
    <p v-if="goal.per_month !== null" class="font-medium">
      {{ t('goals.perMonth', { amount: amount(goal.per_month) }) }}
    </p>
    <div class="flex flex-wrap gap-2">
      <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('change')">
        {{ goal.state === 'unlinked' ? t('goals.chooseAgain') : t('goals.change') }}
        <span class="sr-only">{{ goal.name }}</span>
      </UiButton>
      <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('remove')">
        {{ t('goals.delete.action') }}
        <span class="sr-only">{{ goal.name }}</span>
      </UiButton>
    </div>
  </li>
</template>
