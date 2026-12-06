<script setup lang="ts">
// The empty view of a feature that a later issue builds. The feature's own i18n
// namespace supplies the title and the lead.
import { GovueEmptyState, GovuePage } from '@ostendorf-cloud/govue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ feature: string }>()
const { t } = useI18n()
</script>

<template>
  <GovuePage width="shell" :title="t(`${props.feature}.title`)" :lead="t(`${props.feature}.lead`)">
    <GovueEmptyState
      :title="t('common.placeholder.title')"
      :description="t('common.placeholder.description')"
    />
  </GovuePage>
</template>
