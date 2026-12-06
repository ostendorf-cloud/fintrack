<script setup lang="ts">
// A project's total cost. The cost counts positive, so a negative total is a net credit,
// for example refunds above the spending. It shows with an explicit plus and the words
// "Net credit", never as a plain minus that could read as a saving or an overspend.
import { GovueBadge } from '@ostendorf-cloud/govue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import { absDecimal, isNegative } from '../lib/money'
import { useFormat } from '../lib/useFormat'

const props = defineProps<{ cost: string; currency: string }>()
const { t } = useI18n()
const format = useFormat()

const credit = computed(() => isNegative(props.cost))
const text = computed(() =>
  credit.value
    ? `+${format.money(absDecimal(props.cost), props.currency)}`
    : format.money(props.cost, props.currency),
)
</script>

<template>
  <span class="tabular-nums">{{ text }}</span>
  <GovueBadge v-if="credit" class="ml-2">{{ t('projects.credit') }}</GovueBadge>
</template>
