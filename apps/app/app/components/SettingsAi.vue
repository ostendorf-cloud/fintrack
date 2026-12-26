<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The switches of the category suggestions, what the model gets and what it used today.
const { t } = useI18n()
const session = useSessionStore()
const { count } = useFormat()
const notify = useNotify()
const { setAiEnabled } = useMutations()

const query = useAiQuery()
const ai = computed(() => query.data.value)

const switches = computed(() => {
  const personal = session.me?.personal_space_id
  const household = session.household
  return [
    ...(personal ? [{ id: personal, label: t('settings.ai.personal'), note: '' }] : []),
    ...(household
      ? [
          {
            id: household.id,
            label: t('settings.ai.household', { name: household.name }),
            note: t('settings.ai.householdNote'),
          },
        ]
      : []),
  ].map((entry) => ({
    ...entry,
    enabled: ai.value?.spaces.some((space) => space.space_id === entry.id && space.enabled) ?? false,
  }))
})

const used = computed(() => {
  const status = ai.value
  if (!status?.daily_tokens) return null
  return {
    text: t('settings.ai.used', { used: count(status.tokens_used), limit: count(status.daily_tokens) }),
    length: Math.min(100, (status.tokens_used / status.daily_tokens) * 100),
  }
})

async function set(spaceId: string, enabled: boolean) {
  try {
    await setAiEnabled.mutateAsync({ spaceId, enabled })
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.ai.title') }}</h2>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-3">
      <p class="text-sm text-muted-foreground">{{ t('settings.ai.text') }}</p>
      <div v-if="!ai && query.status.value !== 'error'" role="status">
        <span class="sr-only">{{ t('states.loading') }}</span>
        <UiSkeleton class="h-16" />
      </div>
      <UiAlert v-else-if="!ai" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ t('settings.ai.failed') }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <template v-else>
        <p class="text-sm break-words">
          {{ ai.model ? t('settings.ai.model', { model: ai.model }) : t('settings.ai.unconfigured') }}
        </p>
        <div v-for="entry in switches" :key="entry.id" class="flex flex-col gap-1">
          <div class="flex min-h-11 items-center gap-3">
            <UiSwitch
              :id="`ai-${entry.id}`"
              :model-value="entry.enabled"
              :disabled="setAiEnabled.isLoading.value || (!ai.available && !entry.enabled)"
              :aria-describedby="entry.note ? `ai-${entry.id}-note` : undefined"
              @update:model-value="(value: boolean) => set(entry.id, value)"
            />
            <UiLabel :for="`ai-${entry.id}`" class="font-normal">{{ entry.label }}</UiLabel>
          </div>
          <p v-if="entry.note" :id="`ai-${entry.id}-note`" class="text-sm text-muted-foreground">
            {{ entry.note }}
          </p>
        </div>
        <div v-if="used" class="flex flex-col gap-1">
          <p class="text-sm tabular-nums">{{ used.text }}</p>
          <StatisticsBar :length="used.length" />
        </div>
      </template>
    </UiCardContent>
  </UiCard>
</template>
