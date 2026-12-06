<script setup lang="ts">
// The leftover per month as columns on one baseline. One series, so no legend: the title
// of the card names it. A column grows up from zero for a surplus and down for a deficit.
// Marks wear the accent token, text wears text tokens. A deficit also reads from the sign
// in the label and the table, not from colour alone. Column heights are fractions made by
// ratio() from decimal strings, never from a money Number.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Leftover } from '../api/types'
import { isNegative, maxAbs, ratio, absDecimal } from '../lib/money'
import { useFormat } from '../lib/useFormat'

const props = defineProps<{ items: Leftover[]; label: string }>()

const { t } = useI18n()
const format = useFormat()

const WIDTH = 600
const HEIGHT = 220
const TOP = 28
const BOTTOM = 28
const BASELINE = (TOP + HEIGHT - BOTTOM) / 2
const HALF = (HEIGHT - TOP - BOTTOM) / 2
const THICKNESS = 24
const RADIUS = 4

const scale = computed(() => maxAbs(props.items.map((item) => item.leftover)))

const columns = computed(() => {
  const slot = WIDTH / Math.max(props.items.length, 1)
  return props.items.map((item, index) => {
    const negative = isNegative(item.leftover)
    const height = Math.max(ratio(absDecimal(item.leftover), scale.value) * HALF, 1)
    const width = Math.min(THICKNESS, slot - 8)
    const x = index * slot + (slot - width) / 2
    const r = Math.min(RADIUS, height, width / 2)
    // A path rounds the data end and keeps the baseline end square.
    const d = negative
      ? `M${x} ${BASELINE}h${width}v${height - r}a${r} ${r} 0 0 1 ${-r} ${r}h${-(width - 2 * r)}a${r} ${r} 0 0 1 ${-r} ${-r}z`
      : `M${x} ${BASELINE}v${-(height - r)}a${r} ${r} 0 0 1 ${r} ${-r}h${width - 2 * r}a${r} ${r} 0 0 1 ${r} ${r}v${height - r}z`
    return {
      item,
      d,
      negative,
      centre: x + width / 2,
      slotX: index * slot,
      slot,
      labelY: negative ? BASELINE + height + 16 : BASELINE - height - 8,
      name: format.month(item.month),
      short: format.month(item.month, 'short'),
      value: format.money(item.leftover, item.currency),
    }
  })
})

const summary = computed(() =>
  columns.value.map((column) => `${column.name}: ${column.value}`).join(', '),
)
</script>

<template>
  <div>
    <svg
      :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
      class="h-auto w-full"
      role="img"
      :aria-label="`${label}. ${summary}`"
    >
      <line
        :x1="0"
        :x2="WIDTH"
        :y1="BASELINE"
        :y2="BASELINE"
        stroke-width="1"
        style="stroke: var(--color-border-strong)"
      />
      <g v-for="column in columns" :key="column.item.month">
        <path
          :d="column.d"
          :data-negative="column.negative || undefined"
          style="fill: var(--color-accent-strong)"
        />
        <text
          v-if="column === columns[columns.length - 1]"
          :x="column.centre"
          :y="column.labelY"
          text-anchor="middle"
          font-size="13"
          style="fill: var(--color-text)"
        >
          {{ column.value }}
        </text>
        <text
          :x="column.centre"
          :y="HEIGHT - 8"
          text-anchor="middle"
          font-size="12"
          style="fill: var(--color-text-muted)"
        >
          {{ column.short }}
        </text>
        <!-- The hit target is the whole slot, larger than the mark. -->
        <rect :x="column.slotX" :y="0" :width="column.slot" :height="HEIGHT" fill="transparent">
          <title>{{ column.name }}: {{ column.value }}</title>
        </rect>
      </g>
    </svg>

    <details class="mt-2 text-sm text-text-muted">
      <summary class="min-h-11 cursor-pointer py-2">{{ t('shared.showTable') }}</summary>
      <table class="w-full text-left text-text">
        <caption class="sr-only">
          {{
            label
          }}
        </caption>
        <thead>
          <tr>
            <th scope="col" class="py-1 pr-4 font-medium">{{ t('dashboard.table.month') }}</th>
            <th scope="col" class="py-1 text-right font-medium">
              {{ t('dashboard.table.leftover') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="column in columns" :key="column.item.month">
            <th scope="row" class="py-1 pr-4 font-normal">{{ column.name }}</th>
            <td class="py-1 text-right tabular-nums">{{ column.value }}</td>
          </tr>
        </tbody>
      </table>
    </details>
  </div>
</template>
