<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { TriangleAlert } from '@lucide/vue'

// Names the own banks whose consent ends soon or has ended. It cannot be dismissed. The page Bank
// access says it on the cards, so the banner is not there.
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const { dateTime } = useFormat()
const now = useNow()
const connections = useConnectionsQuery()

const notices = computed(() => {
  if (route.path.replace(/\/$/, '') === localePath('/bank-access')) return []
  if (connections.status.value !== 'success') return []
  return (connections.data.value?.items ?? []).flatMap((connection) => {
    const notice = consentNotice(connection, now.value)
    return notice ? [{ connection, notice }] : []
  })
})
</script>

<template>
  <section v-if="notices.length > 0" class="mb-6" :aria-label="t('banks.consent.label')">
    <UiAlert role="note">
      <TriangleAlert aria-hidden="true" />
      <UiAlertDescription>
        <p v-for="{ connection, notice } in notices" :key="connection.id" class="break-words">
          {{
            notice === 'ending' && connection.consent_expires_at
              ? t('banks.consent.ending', {
                  bank: connection.bank_name,
                  time: dateTime(connection.consent_expires_at),
                })
              : t('banks.consent.ended', { bank: connection.bank_name })
          }}
        </p>
        <NuxtLink :to="localePath('/bank-access')" class="inline-block py-1 underline underline-offset-4">
          {{ t('banks.consent.action') }}
        </NuxtLink>
      </UiAlertDescription>
    </UiAlert>
  </section>
</template>
