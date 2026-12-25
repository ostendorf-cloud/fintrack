<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@fintrack/api-client'

// The figures of the chosen month. Each one opens its list, the savings rate the one of what is left.
const props = defineProps<{
  figures: Schemas['StatisticsMonth']
  currency: string
  choice: StatisticsChoice
}>()
const { t } = useI18n()
const { money, percent, monthName } = useFormat()
const { list } = useStatisticsLinks(() => props.choice)

const items = computed(() => {
  const month = props.figures.month
  const item = (figure: Figure, value: string, text: string) => ({
    name: t(`statistics.figure.${figure}`),
    text,
    to: list(figureFilter(figure, month)),
    value,
  })
  const amount = (figure: Figure, value: string) => item(figure, value, money(value, props.currency))
  const rate = props.figures.savings_rate
  return [
    amount('income', props.figures.income),
    amount('spending', props.figures.spending),
    amount('remaining', props.figures.remaining),
    amount('saved', props.figures.saved),
    {
      name: t('statistics.figure.savingsRate'),
      text: rate === null ? t('statistics.noRate') : percent(rate),
      to: rate === null ? null : list(figureFilter('remaining', month)),
    },
  ]
})
</script>

<template>
  <dl class="grid grid-cols-2 gap-3 lg:grid-cols-5">
    <div v-for="item in items" :key="item.name" class="flex min-w-0 flex-col gap-1 rounded-lg border p-4">
      <dt class="text-sm text-muted-foreground">{{ item.name }}</dt>
      <dd class="text-lg font-semibold break-words">
        <StatisticsAmount
          v-if="item.to"
          :to="item.to"
          :label="
            t('statistics.open', { name: item.name, month: monthName(figures.month), amount: item.text })
          "
        >
          {{ item.text }}
        </StatisticsAmount>
        <span v-else class="text-sm font-normal">{{ item.text }}</span>
      </dd>
    </div>
  </dl>
</template>
