<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Why questions do not work, or what they leave out.
const { t } = useI18n()
const localePath = useLocalePath()
const { state, householdOff } = useQuestionAccess()
</script>

<template>
  <UiAlert v-if="state === 'unconfigured'" role="status">
    <UiAlertDescription>{{ t('questions.unconfigured') }}</UiAlertDescription>
  </UiAlert>
  <UiAlert v-else-if="state === 'off'" role="status">
    <UiAlertDescription>
      <p>{{ t('questions.off') }}</p>
      <NuxtLink
        :to="localePath('/settings')"
        class="inline-flex min-h-6 items-center underline max-md:min-h-11"
      >
        {{ t('questions.toSettings') }}
      </NuxtLink>
    </UiAlertDescription>
  </UiAlert>
  <p v-else-if="householdOff" class="text-sm text-muted-foreground">{{ t('questions.householdOff') }}</p>
</template>
