<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A figure that opens the list behind it. The label names the figure for a screen reader, because
// the amount alone does not.
defineProps<{ to: string; label: string }>()
</script>

<template>
  <NuxtLink
    :to="to"
    :aria-label="label"
    class="inline-flex min-h-6 items-center tabular-nums underline underline-offset-4 max-md:min-h-11"
  >
    <slot />
  </NuxtLink>
</template>
