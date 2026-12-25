<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled file input with a hint and the error of its field. The error is a message key. It is
// the native input, because the input of the library is bound to a text value.
const props = defineProps<{ label: string; hint: string; error?: string; accept: string }>()
const emit = defineEmits<{ select: [file: File | null] }>()
const { t } = useI18n()
const id = useId()
const describedBy = computed(() => [`${id}-hint`, props.error ? `${id}-error` : ''].join(' ').trim())

function change(event: Event) {
  emit('select', (event.target as HTMLInputElement).files?.[0] ?? null)
}
</script>

<template>
  <UiField :data-invalid="!!error">
    <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
    <input
      :id="id"
      type="file"
      :accept="accept"
      aria-required="true"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      class="w-full min-w-0 rounded-md border border-input p-1.5 text-sm outline-none file:mr-3 file:rounded-sm file:border-0 file:bg-secondary file:px-3 file:py-1.5 file:text-sm file:font-medium file:text-secondary-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive max-md:min-h-11"
      @change="change"
    />
    <UiFieldDescription :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
