<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { VisArea, VisAxis, VisLine, VisScatter, VisXYContainer } from '@unovis/vue'
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
  type ChartConfig,
} from '#ui/components/ui/chart'

// The balance of today and the one expected at the end of each month, with its range as an area.
const props = defineProps<{
  balance: string
  months: Schemas['ForecastMonth'][]
  currency: string
}>()
const { t } = useI18n()
const { money, monthName, tick } = useFormat()
const heading = useId()

const config = computed<ChartConfig>(() => ({
  balance: { label: t('forecast.course.expected'), color: 'var(--chart-1)' },
  range: { label: t('forecast.course.range'), color: 'var(--chart-1)' },
}))

interface Point {
  index: number
  label: string
  amount: number
  low: number
  high: number
  text: { period: string; balance: string; range: string }
}

// A chart needs numbers. The texts keep the amounts as they came.
const points = computed<Point[]>(() => {
  const rows = [
    {
      label: t('forecast.course.today'),
      period: t('forecast.course.today'),
      amount: props.balance,
      low: props.balance,
      high: props.balance,
    },
    ...props.months.map((item) => ({
      label: monthName(item.month, 'short'),
      period: monthName(item.month),
      amount: item.amount,
      low: item.low,
      high: item.high,
    })),
  ]
  return rows.map((row, index) => ({
    index,
    label: row.label,
    amount: Number(row.amount),
    low: Number(row.low),
    high: Number(row.high),
    text: {
      period: row.period,
      balance: money(row.amount, props.currency),
      range: t('forecast.between', {
        low: money(row.low, props.currency),
        high: money(row.high, props.currency),
      }),
    },
  }))
})

const x = (point: Point) => point.index
const amount = (point: Point) => point.amount
const low = (point: Point) => point.low
const height = (point: Point) => point.high - point.low
const labelTick = (index: number | Date) => points.value[Number(index)]?.label ?? ''
const valueTick = (value: number | Date) => tick(Number(value))

const render = componentToString(config.value, ChartTooltipContent, {
  labelFormatter: (at: number | Date) => points.value[Number(at)]?.text.period ?? '',
})
const tooltip = (point: Point, at: number | Date) =>
  render?.({ balance: point.text.balance, range: point.text.range, period: point.text.period }, at) ?? ''
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3" :aria-labelledby="heading">
    <h2 :id="heading" class="font-semibold">{{ t('forecast.course.title') }}</h2>
    <ul class="flex flex-wrap gap-4 text-sm">
      <li class="flex items-center gap-1.5">
        <svg class="h-2 w-6" aria-hidden="true">
          <line x1="0" y1="4" x2="24" y2="4" stroke="var(--chart-1)" stroke-width="2" />
        </svg>
        {{ t('forecast.course.expected') }}
      </li>
      <li class="flex items-center gap-1.5">
        <svg class="h-3 w-6" aria-hidden="true">
          <rect width="100%" height="100%" fill="var(--chart-1)" fill-opacity="0.2" />
        </svg>
        {{ t('forecast.course.range') }}
      </li>
    </ul>
    <ChartContainer
      :config="config"
      class="aspect-auto h-56"
      role="img"
      :aria-label="t('forecast.course.chart')"
    >
      <VisXYContainer :data="points" :duration="0">
        <VisArea
          :x="x"
          :y="height"
          :baseline="low"
          color="var(--chart-1)"
          :opacity="0.2"
          curve-type="linear"
        />
        <VisLine :x="x" :y="amount" color="var(--chart-1)" :line-width="2" curve-type="linear" />
        <VisScatter :x="x" :y="amount" color="var(--chart-1)" :size="6" />
        <VisAxis
          type="x"
          :tick-format="labelTick"
          :tick-values="points.map(x)"
          :grid-line="false"
          :tick-text-hide-overlapping="true"
        />
        <VisAxis type="y" :tick-format="valueTick" :num-ticks="4" :domain-line="false" :tick-line="false" />
        <ChartTooltip />
        <ChartCrosshair :template="tooltip" color="transparent" />
      </VisXYContainer>
    </ChartContainer>
    <p class="text-sm text-muted-foreground">{{ t('forecast.course.note') }}</p>
    <details>
      <summary class="min-h-6 cursor-pointer text-sm max-md:min-h-11">{{ t('statistics.data') }}</summary>
      <div class="overflow-x-auto" tabindex="0" role="group" :aria-label="t('forecast.course.title')">
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b">
              <th scope="col" class="p-2 text-left font-medium">{{ t('statistics.month') }}</th>
              <th scope="col" class="p-2 text-right font-medium">{{ t('forecast.course.expected') }}</th>
              <th scope="col" class="p-2 text-right font-medium">{{ t('forecast.course.low') }}</th>
              <th scope="col" class="p-2 text-right font-medium">{{ t('forecast.course.high') }}</th>
              <th scope="col" class="p-2 text-right font-medium">{{ t('forecast.based.contracts') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in months" :key="item.month" class="border-b">
              <th scope="row" class="p-2 text-left font-normal whitespace-nowrap">
                {{ monthName(item.month) }}
              </th>
              <td
                v-for="(value, index) in [item.amount, item.low, item.high, item.contracts]"
                :key="index"
                class="p-2 text-right whitespace-nowrap tabular-nums"
              >
                {{ money(value, currency) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </details>
  </section>
</template>
