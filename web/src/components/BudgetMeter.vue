<script setup lang="ts">
// A project's cost against its budget. The fill is a fraction made by ratio() from two
// decimal strings. Over budget shows as a word and a badge, not as colour alone. A cost
// counts positive, so a negative one is a net credit: the meter stays at zero and the
// project is never over budget.
import { GovueBadge } from '@ostendorf-cloud/govue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import { compareDecimal, isNegative, ratio } from '../lib/money'

const props = defineProps<{ cost: string; budget: string }>()
const { t } = useI18n()

const credit = computed(() => isNegative(props.cost))
const over = computed(() => !credit.value && compareDecimal(props.cost, props.budget) > 0)
const percent = computed(() => (credit.value ? 0 : ratio(props.cost, props.budget) * 100))
</script>

<template>
  <div class="flex items-center gap-3">
    <div
      class="h-2 w-32 overflow-hidden rounded-full bg-bg-subtle"
      role="meter"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuenow="percent"
      :aria-label="t('projects.meter')"
    >
      <div
        class="h-full rounded-full"
        :style="{
          width: `${percent}%`,
          backgroundColor: over ? 'var(--color-danger-strong)' : 'var(--color-accent-strong)',
        }"
      />
    </div>
    <GovueBadge v-if="over" kind="danger">{{ t('projects.overBudget') }}</GovueBadge>
  </div>
</template>
