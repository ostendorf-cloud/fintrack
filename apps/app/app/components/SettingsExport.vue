<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download } from '@lucide/vue'

// The three downloads. They go through the API client, so a refusal shows as a message and not as a
// page of the API.
const { t } = useI18n()
const { $api } = useNuxtApp()
const notify = useNotify()

const downloads = [
  { path: '/v1/exports/accounts', file: 'accounts.csv', label: messageKey('settings.export.accounts') },
  {
    path: '/v1/exports/transactions',
    file: 'transactions.csv',
    label: messageKey('settings.export.transactions'),
  },
  { path: '/v1/exports/data', file: 'data.json', label: messageKey('settings.export.data') },
] as const

const busy = ref(false)

async function download(item: (typeof downloads)[number]) {
  busy.value = true
  try {
    const content = body(await $api.GET(item.path, { parseAs: 'blob' })) as unknown as Blob
    const address = URL.createObjectURL(content)
    const link = document.createElement('a')
    link.href = address
    link.download = item.file
    link.click()
    URL.revokeObjectURL(address)
  } catch (error) {
    notify.failure(error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.export.title') }}</h2>
      <UiCardDescription>{{ t('settings.export.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex flex-wrap gap-2">
      <UiButton
        v-for="item in downloads"
        :key="item.path"
        variant="outline"
        class="h-auto min-h-9 whitespace-normal max-md:min-h-11"
        :disabled="busy"
        @click="download(item)"
      >
        <Download aria-hidden="true" />
        {{ t(item.label) }}
      </UiButton>
    </UiCardContent>
  </UiCard>
</template>
