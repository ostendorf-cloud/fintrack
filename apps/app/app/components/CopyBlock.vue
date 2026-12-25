<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Check, Copy } from '@lucide/vue'

// A value to copy into another system, with its name and a copy button.
const props = defineProps<{ label: string; value: string }>()
const { t } = useI18n()
const id = useId()
const copied = ref(false)

async function copy() {
  try {
    await navigator.clipboard.writeText(props.value)
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
    // The browser refuses the clipboard. The text is selected, so that it can be copied by hand.
    const element = document.getElementById(id)
    if (element) window.getSelection()?.selectAllChildren(element)
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-1.5">
    <div class="flex items-center justify-between gap-2">
      <span :id="`${id}-label`" class="text-sm font-medium">{{ label }}</span>
      <UiButton type="button" variant="outline" size="sm" class="max-md:h-11" @click="copy">
        <Check v-if="copied" aria-hidden="true" />
        <Copy v-else aria-hidden="true" />
        {{ copied ? t('copy.done') : t('copy.action') }}
        <span class="sr-only">{{ label }}</span>
      </UiButton>
    </div>
    <pre
      tabindex="0"
      role="region"
      :aria-labelledby="`${id}-label`"
      class="break-all whitespace-pre-wrap rounded-md border bg-muted p-3 font-mono text-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
    ><code :id="id">{{ value }}</code></pre>
    <span class="sr-only" role="status">{{ copied ? t('copy.done') : '' }}</span>
  </div>
</template>
