<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { VisAxis, VisGroupedBar, VisXYContainer } from '@unovis/vue'
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
  type ChartConfig,
} from '#ui/components/ui/chart'

// Income and spending per month as grouped bars, with the same data as a table below. Spending has
// stripes, so the two differ without their colors.
const props = defineProps<{
  months: Schemas['StatisticsMonth'][]
  currency: string
  choice: StatisticsChoice
}>()
const { t } = useI18n()
const { money, monthName, tick } = useFormat()
const { list } = useStatisticsLinks(() => props.choice)

const config = computed<ChartConfig>(() => ({
  income: { label: t('statistics.figure.income'), color: 'var(--chart-1)' },
  spending: { label: t('statistics.figure.spending'), color: 'var(--chart-4)' },
}))

interface Point {
  index: number
  income: number
  spending: number
  text: { period: string; income: string; spending: string }
}
// A bar needs a number for its length. Every text comes from the decimal string.
const points = computed<Point[]>(() =>
  props.months.map((item, index) => ({
    index,
    income: Number(item.income),
    spending: Number(item.spending),
    text: {
      period: monthName(item.month),
      income: money(item.income, props.currency),
      spending: money(item.spending, props.currency),
    },
  })),
)

const x = (point: Point) => point.index
const y = [(point: Point) => point.income, (point: Point) => point.spending]
const color = (_: Point, series: number) => ['var(--chart-1)', 'var(--chart-4)'][series]!
const pattern = (_: Point, series: number) => (series === 1 ? 'stripes-diagonal' : undefined)
const monthTick = (index: number | Date) => {
  const item = props.months[Number(index)]
  return item ? monthName(item.month, 'short') : ''
}
const valueTick = (value: number | Date) => tick(Number(value))

// The period stays in the text of a point although no series shows it: the tooltip is cached by its text.
const render = componentToString(config.value, ChartTooltipContent, {
  labelFormatter: (at: number | Date) => points.value[Number(at)]?.text.period ?? '',
})
const tooltip = (point: Point, at: number | Date) => render?.(point.text, at) ?? ''

const cell = (figure: Figure, month: string, amount: string) => ({
  to: list(figureFilter(figure, month)),
  text: money(amount, props.currency),
  label: t('statistics.open', {
    name: t(`statistics.figure.${figure}`),
    month: monthName(month),
    amount: money(amount, props.currency),
  }),
})
const rows = computed(() =>
  props.months.map((item) => ({
    month: item.month,
    cells: [cell('income', item.month, item.income), cell('spending', item.month, item.spending)],
  })),
)
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3" aria-labelledby="statistics-months">
    <h2 id="statistics-months" class="font-semibold">{{ t('statistics.months.title') }}</h2>
    <ul class="flex flex-wrap gap-4 text-sm">
      <li class="flex items-center gap-1.5">
        <svg class="size-3" aria-hidden="true"><rect width="100%" height="100%" fill="var(--chart-1)" /></svg>
        {{ t('statistics.figure.income') }}
      </li>
      <li class="flex items-center gap-1.5">
        <svg class="size-3" aria-hidden="true">
          <rect
            width="100%"
            height="100%"
            fill="var(--chart-4)"
            mask="url(#vis-pattern-fill-stripes-diagonal)"
          />
        </svg>
        {{ t('statistics.figure.spending') }}
      </li>
    </ul>
    <ChartContainer
      :config="config"
      class="aspect-auto h-64"
      role="img"
      :aria-label="t('statistics.months.chart')"
    >
      <VisXYContainer :data="points" :duration="0">
        <VisGroupedBar
          :x="x"
          :y="y"
          :color="color"
          :pattern="pattern"
          :rounded-corners="4"
          :bar-padding="0.15"
          :group-max-width="48"
        />
        <VisAxis
          type="x"
          :tick-format="monthTick"
          :tick-values="points.map(x)"
          :grid-line="false"
          :tick-text-hide-overlapping="true"
        />
        <VisAxis type="y" :tick-format="valueTick" :num-ticks="4" :domain-line="false" :tick-line="false" />
        <ChartTooltip />
        <ChartCrosshair :template="tooltip" color="transparent" />
      </VisXYContainer>
    </ChartContainer>
    <details>
      <summary class="min-h-6 cursor-pointer text-sm max-md:min-h-11">{{ t('statistics.data') }}</summary>
      <div class="overflow-x-auto" tabindex="0" role="group" :aria-label="t('statistics.months.title')">
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b">
              <th scope="col" class="p-2 text-left font-medium">{{ t('statistics.month') }}</th>
              <th scope="col" class="p-2 text-right font-medium">{{ t('statistics.figure.income') }}</th>
              <th scope="col" class="p-2 text-right font-medium">{{ t('statistics.figure.spending') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.month" class="border-b">
              <th scope="row" class="p-2 text-left font-normal whitespace-nowrap">
                {{ monthName(row.month) }}
              </th>
              <td v-for="(entry, series) in row.cells" :key="series" class="p-2 text-right whitespace-nowrap">
                <StatisticsAmount :to="entry.to" :label="entry.label">{{ entry.text }}</StatisticsAmount>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </details>
  </section>
</template>
