<script setup lang="ts">
// Spending by category as horizontal bars on one baseline, largest first. One series, one
// hue, no legend. The label and the value are text in text tokens, so the figures are
// always readable and no table view is needed. Bar length is a fraction made by ratio()
// from decimal strings, never from a money Number.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import { absDecimal, compareDecimal, maxAbs, ratio } from '../lib/money'
import { useFormat } from '../lib/useFormat'

export interface BarItem {
  key: string
  label: string
  amount: string
  currency: string
}

const props = defineProps<{ items: BarItem[]; label: string }>()

const format = useFormat()

const rows = computed(() => {
  const scale = maxAbs(props.items.map((item) => item.amount))
  return [...props.items]
    .sort((a, b) => compareDecimal(absDecimal(b.amount), absDecimal(a.amount)))
    .map((item) => ({
      ...item,
      // At least 1 % so a small amount stays visible.
      percent: Math.max(ratio(absDecimal(item.amount), scale) * 100, 1),
      // Spending counts negative, so a positive net amount is a credit. It shows with an
      // explicit plus and the word, never as a bare figure that reads like spending.
      credit: compareDecimal(item.amount, '0') > 0,
      value:
        compareDecimal(item.amount, '0') > 0
          ? `+${format.money(item.amount, item.currency)}`
          : format.money(item.amount, item.currency),
    }))
})
const { t } = useI18n()
</script>

<template>
  <ul :aria-label="label" class="flex flex-col gap-3">
    <li v-for="row in rows" :key="row.key" class="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1">
      <span class="truncate text-text">{{ row.label }}</span>
      <span class="text-right tabular-nums text-text">
        {{ row.value }}
        <span v-if="row.credit"> {{ t('dashboard.categories.credit') }}</span>
      </span>
      <span class="col-span-2 block h-3" aria-hidden="true">
        <!-- 12px thick, rounded data end, square at the left baseline. -->
        <span
          class="block h-full rounded-r"
          :style="{ width: `${row.percent}%`, backgroundColor: 'var(--color-accent-strong)' }"
        />
      </span>
    </li>
  </ul>
</template>
