<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The counterparties with the most spending in the chosen month.
const props = defineProps<{
  counterparties: Schemas['StatisticsCounterparty'][]
  currency: string
  choice: StatisticsChoice
}>()
const { t } = useI18n()
const { money, monthName } = useFormat()
const { list } = useStatisticsLinks(() => props.choice)

const rows = computed(() => {
  const lengths = barLengths(props.counterparties.map((item) => item.spent))
  return props.counterparties.map((item, index) => {
    const text = money(item.spent, props.currency)
    return {
      name: item.name,
      text,
      length: lengths[index]!,
      to: list(figureFilter('spending', props.choice.month, { counterparty: item.name })),
      label: t('statistics.open', { name: item.name, month: monthName(props.choice.month), amount: text }),
    }
  })
})
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3" aria-labelledby="statistics-counterparties">
    <h2 id="statistics-counterparties" class="font-semibold">{{ t('statistics.counterparties.title') }}</h2>
    <p v-if="rows.length === 0" class="text-sm text-muted-foreground">
      {{ t('statistics.counterparties.empty') }}
    </p>
    <ul v-else class="divide-y rounded-lg border bg-card" :aria-label="t('statistics.counterparties.title')">
      <li v-for="item in rows" :key="item.name" class="flex flex-col gap-2 p-4">
        <div class="flex flex-wrap items-baseline justify-between gap-x-4">
          <p class="min-w-0 font-medium break-words">{{ item.name }}</p>
          <p class="font-semibold">
            <StatisticsAmount :to="item.to" :label="item.label">{{ item.text }}</StatisticsAmount>
          </p>
        </div>
        <StatisticsBar :length="item.length" />
      </li>
    </ul>
    <p class="text-sm text-muted-foreground">{{ t('statistics.counterparties.note') }}</p>
  </section>
</template>
