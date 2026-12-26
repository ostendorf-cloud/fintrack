<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { VisAxis, VisLine, VisScatter, VisXYContainer } from '@unovis/vue'
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
  type ChartConfig,
} from '#ui/components/ui/chart'

// The balances at the end of each month as a line. What is computed back from the transactions is a
// dashed line of its own. Balances open no list: they come from the bank. The net worth draws its
// course with it too, under its own names.
const props = defineProps<{
  balances: Schemas['StatisticsBalance'][]
  currency: string
  title?: string
  chartLabel?: string
  seriesName?: string
}>()
const { t } = useI18n()
const { money, monthName, tick } = useFormat()
const heading = useId()
const title = computed(() => props.title ?? t('statistics.balances.title'))
const chartLabel = computed(() => props.chartLabel ?? t('statistics.balances.chart'))
const seriesName = computed(() => props.seriesName ?? t('statistics.balances.balance'))

const config = computed<ChartConfig>(() => ({
  balance: { label: seriesName.value, color: 'var(--chart-1)' },
}))

interface Point {
  index: number
  month: string
  amount: number | undefined
  stored: number | undefined
  computed: number | undefined
  text: { period: string; balance: string } | null
}

// One point per month from the first balance on. A month without one leaves a gap.
const points = computed<Point[]>(() => {
  const first = props.balances[0]?.month
  const last = props.balances.at(-1)?.month
  if (!first || !last) return []
  const months: string[] = []
  for (let month = first; month <= last; month = addMonths(month, 1)) months.push(month)
  const found = months.map((month) => props.balances.find((item) => item.month === month))
  return months.map((month, index) => {
    const item = found[index]
    // A line needs a number for the height of a point.
    const amount = item ? Number(item.amount) : undefined
    // The dashed line reaches the stored point beside a computed one.
    const dashed = item?.computed || found[index - 1]?.computed || found[index + 1]?.computed
    return {
      index,
      month,
      amount,
      stored: item?.computed ? undefined : amount,
      computed: dashed ? amount : undefined,
      text: item ? { period: monthName(month), balance: money(item.amount, props.currency) } : null,
    }
  })
})

const x = (point: Point) => point.index
const all = (point: Point) => point.amount
const stored = (point: Point) => point.stored
const computedPart = (point: Point) => point.computed
const monthTick = (index: number | Date) => {
  const point = points.value[Number(index)]
  return point ? monthName(point.month, 'short') : ''
}
const valueTick = (value: number | Date) => tick(Number(value))

// The period stays in the text of a point although no series shows it: the tooltip is cached by its text.
const render = componentToString(config.value, ChartTooltipContent, {
  labelFormatter: (at: number | Date) => points.value[Number(at)]?.text?.period ?? '',
})
const tooltip = (point: Point, at: number | Date) => (point.text ? (render?.(point.text, at) ?? '') : '')

const hasComputed = computed(() => props.balances.some((item) => item.computed))
const hasMissing = computed(() => props.balances.some((item) => item.accounts_missing > 0))
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3" :aria-labelledby="heading">
    <h2 :id="heading" class="font-semibold">{{ title }}</h2>
    <p v-if="balances.length === 0" class="text-sm text-muted-foreground">
      {{ t('statistics.balances.empty') }}
    </p>
    <template v-else>
      <ul v-if="hasComputed" class="flex flex-wrap gap-4 text-sm">
        <li class="flex items-center gap-1.5">
          <svg class="h-2 w-6" aria-hidden="true">
            <line x1="0" y1="4" x2="24" y2="4" stroke="var(--chart-1)" stroke-width="2" />
          </svg>
          {{ t('statistics.balances.stored') }}
        </li>
        <li class="flex items-center gap-1.5">
          <svg class="h-2 w-6" aria-hidden="true">
            <line
              x1="0"
              y1="4"
              x2="24"
              y2="4"
              stroke="var(--chart-1)"
              stroke-width="2"
              stroke-dasharray="4 4"
            />
          </svg>
          {{ t('statistics.balances.computed') }}
        </li>
      </ul>
      <ChartContainer :config="config" class="aspect-auto h-56" role="img" :aria-label="chartLabel">
        <VisXYContainer :data="points" :duration="0">
          <VisLine :x="x" :y="stored" color="var(--chart-1)" :line-width="2" curve-type="linear" />
          <VisLine
            :x="x"
            :y="computedPart"
            color="var(--chart-1)"
            :line-width="2"
            curve-type="linear"
            :line-dash-array="[4, 4]"
          />
          <VisScatter :x="x" :y="all" color="var(--chart-1)" :size="8" />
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
      <p v-if="hasComputed" class="text-sm text-muted-foreground">{{ t('statistics.balances.note') }}</p>
      <p v-if="hasMissing" class="text-sm text-muted-foreground">
        {{ t('statistics.balances.missingNote') }}
      </p>
      <details>
        <summary class="min-h-6 cursor-pointer text-sm max-md:min-h-11">{{ t('statistics.data') }}</summary>
        <div class="overflow-x-auto" tabindex="0" role="group" :aria-label="title">
          <table class="w-full text-sm">
            <thead>
              <tr class="border-b">
                <th scope="col" class="p-2 text-left font-medium">{{ t('statistics.month') }}</th>
                <th scope="col" class="p-2 text-right font-medium">{{ seriesName }}</th>
                <th scope="col" class="p-2 text-left font-medium">{{ t('statistics.balances.details') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in balances" :key="item.month" class="border-b">
                <th scope="row" class="p-2 text-left font-normal whitespace-nowrap">
                  {{ monthName(item.month) }}
                </th>
                <td class="p-2 text-right whitespace-nowrap tabular-nums">
                  {{ money(item.amount, currency) }}
                </td>
                <td class="p-2 text-muted-foreground">
                  <span v-if="item.computed" class="block">{{ t('statistics.balances.computed') }}</span>
                  <span v-if="item.accounts_missing > 0" class="block">
                    {{ t('statistics.balances.missing', item.accounts_missing) }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </details>
    </template>
  </section>
</template>
