<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The field for a question. The text stays when sending fails.
const props = defineProps<{ label: string; busy: boolean; disabled?: boolean; hint?: string }>()
const text = defineModel<string>({ required: true })
const emit = defineEmits<{ ask: [question: string] }>()
const { t } = useI18n()
const id = useId()

function submit() {
  const question = text.value.trim()
  if (question && !props.busy && !props.disabled) emit('ask', question)
}
</script>

<template>
  <form class="flex flex-col gap-2" @submit.prevent="submit">
    <UiLabel :for="id">{{ label }}</UiLabel>
    <UiTextarea
      :id="id"
      :model-value="text"
      :maxlength="maxQuestion"
      :disabled="disabled"
      :aria-describedby="hint ? `${id}-hint` : undefined"
      @update:model-value="text = String($event ?? '')"
      @keydown.ctrl.enter.prevent="submit"
      @keydown.meta.enter.prevent="submit"
    />
    <p v-if="hint" :id="`${id}-hint`" class="text-sm text-muted-foreground">{{ hint }}</p>
    <div>
      <UiButton type="submit" class="max-md:h-11" :disabled="busy || disabled || !text.trim()">
        {{ t('questions.ask') }}
      </UiButton>
    </div>
  </form>
</template>
