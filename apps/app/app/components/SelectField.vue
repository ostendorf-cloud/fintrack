<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled select with a hint and the error of its field. The error is a message key. It is the
// native select, because the other one writes a style element at run time, which the policy of the
// app forbids.
const props = defineProps<{
  label: string
  options: { value: string; label: string }[]
  hint?: string
  error?: string
  disabled?: boolean
}>()

const model = defineModel<string>({ required: true })
const { t } = useI18n()
const id = useId()
const describedBy = computed(
  () =>
    [props.hint ? `${id}-hint` : '', props.error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined,
)
</script>

<template>
  <UiField :data-invalid="!!error">
    <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
    <UiNativeSelect
      :id="id"
      v-model="model"
      class="w-full max-md:h-11"
      :disabled="disabled"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
    >
      <UiNativeSelectOption v-for="option in options" :key="option.value" :value="option.value">
        {{ option.label }}
      </UiNativeSelectOption>
    </UiNativeSelect>
    <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
