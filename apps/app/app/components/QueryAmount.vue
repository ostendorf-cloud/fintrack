<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A figure of a result that leads to the transactions behind it.
const props = defineProps<{ amount: string; currency: string; to: Link; label: string }>()
const localePath = useLocalePath()
const { money } = useFormat()
const { t } = useI18n()
const text = computed(() => money(props.amount, props.currency))
</script>

<template>
  <NuxtLink
    :to="localePath(to)"
    :aria-label="t('questions.query.open', { name: label, amount: text })"
    class="inline-flex min-h-6 items-center justify-end tabular-nums underline underline-offset-4 max-md:min-h-11"
  >
    {{ text }}
  </NuxtLink>
</template>
