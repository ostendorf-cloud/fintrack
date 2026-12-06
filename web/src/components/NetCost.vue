<script setup lang="ts">
// A cost sum. Costs count positive, so a negative sum is a net credit, for example refunds
// above the spending. Every view shows it the same way: the amount with its minus and the
// words "Net credit", never as a bare figure that could read as a saving or an overspend.
import { GovueBadge } from '@ostendorf-cloud/govue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import { isNegative } from '../lib/money'
import { useFormat } from '../lib/useFormat'

const props = defineProps<{ amount: string; currency: string }>()
const { t } = useI18n()
const format = useFormat()

const credit = computed(() => isNegative(props.amount))
const text = computed(() => format.money(props.amount, props.currency))
</script>

<template>
  <span class="tabular-nums">{{ text }}</span>
  <GovueBadge v-if="credit" class="ml-2">{{ t('shared.netCredit') }}</GovueBadge>
</template>
