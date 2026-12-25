<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The bar of a list, as long as its percentage of the longest one. The amount beside it says the
// value, so the bar is decoration.
defineProps<{ length: number }>()
</script>

<template>
  <svg class="h-2 w-full overflow-hidden rounded-xs" aria-hidden="true">
    <rect width="100%" height="100%" class="fill-muted" />
    <rect :width="`${length}%`" height="100%" fill="var(--chart-1)" />
  </svg>
</template>
