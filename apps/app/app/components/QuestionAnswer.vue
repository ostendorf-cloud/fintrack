<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The sentence of an answer: plain text and values that the server filled in, never HTML,
// Markdown or a link.
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{ parts: Schemas['AnswerPart'][]; view: StatisticsView }>()
const { money, percent, day, monthName, count } = useFormat()
const { items } = useCategories()
const { name } = useStatisticsCategoryName(() => props.view)

function shown(part: Schemas['AnswerPart']): string {
  switch (part.kind) {
    case 'amount':
      return money(part.value, part.currency ?? '')
    case 'percent':
      return percent(part.value)
    case 'date':
      return day(part.value)
    case 'month':
      return monthName(part.value)
    case 'count':
      return count(Number(part.value))
    case 'category': {
      // A category that is gone keeps the name it had.
      const ids = part.category_ids ?? []
      return items.value.some((item) => ids.includes(item.id)) ? name(ids) : part.value
    }
    default:
      return part.value
  }
}

const text = computed(() => props.parts.map(shown).join(''))
</script>

<template>
  <p class="break-words whitespace-pre-line">{{ text }}</p>
</template>
