<script setup lang="ts">
// The three states every data view shares: loading, failed with a retry, and the content.
import { GovueErrorState, GovueSkeleton } from '@ostendorf-cloud/govue'
import { useI18n } from 'vue-i18n'

defineProps<{
  loading: boolean
  failed: boolean
  requestId?: string
  /** The heading level of the error state. Default 2. */
  headingLevel?: 2 | 3 | 4
}>()
defineEmits<{ retry: [] }>()

const { t } = useI18n()
</script>

<template>
  <GovueErrorState
    v-if="failed"
    :title="t('shared.loadError.title')"
    :message="t('shared.loadError.message')"
    :request-id="requestId || undefined"
    :retry-label="t('shared.loadError.retry')"
    :loading="loading"
    :heading-level="headingLevel"
    @retry="$emit('retry')"
  />
  <div v-else-if="loading" role="status" :aria-label="t('shared.loading')">
    <GovueSkeleton :lines="4" />
  </div>
  <slot v-else />
</template>
