<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, CircleCheck } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const now = useNow()
useHead({ title: () => t('banks.title') })

const applications = useApplicationsQuery()
const connections = useConnectionsQuery()
const application = computed(() => applications.data.value?.items[0] ?? null)
const rows = computed(() => connections.data.value?.items ?? [])

const status = computed<ViewStatus>(() => {
  if (applications.data.value && connections.data.value) return 'content'
  const states = [applications.status.value, connections.status.value]
  return states.includes('error') ? 'error' : 'loading'
})
const error = computed(() => applications.error.value ?? connections.error.value)
function retry() {
  void applications.refetch()
  void connections.refetch()
}

// The return from the bank says in the address how the consent went.
const result = computed(() => parseConsentResult(route.query.result))
function dismiss() {
  const query = { ...route.query }
  delete query.result
  void router.replace({ query })
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('banks.title')"
    :description="t('banks.description')"
    :status="status"
    :error="error"
    empty-title=""
    empty-text=""
    @retry="retry"
  >
    <template #banner>
      <UiAlert
        v-if="result"
        :variant="result === 'connected' ? 'default' : 'destructive'"
        :role="result === 'connected' ? 'status' : 'alert'"
      >
        <CircleCheck v-if="result === 'connected'" aria-hidden="true" />
        <CircleAlert v-else aria-hidden="true" />
        <UiAlertTitle>{{ t(`consentResult.${result}.title`) }}</UiAlertTitle>
        <UiAlertDescription>
          <p>{{ t(`consentResult.${result}.text`) }}</p>
          <UiButton variant="outline" size="sm" class="mt-3 max-md:h-11" @click="dismiss">
            {{ t('consentResult.dismiss') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
    </template>

    <div v-if="applications.data.value" class="flex min-w-0 flex-col gap-6">
      <BankApplicationSection
        :application="application"
        :redirect-url="applications.data.value.redirect_url"
      />
      <section v-if="application || rows.length > 0" aria-labelledby="connections-title">
        <h2 id="connections-title" class="mb-2 font-semibold">{{ t('banks.connections.title') }}</h2>
        <p v-if="rows.length === 0" class="text-sm text-muted-foreground">
          {{ t('banks.connections.empty') }}
        </p>
        <ul v-else class="divide-y rounded-lg border bg-card">
          <ConnectionCard v-for="item in rows" :key="item.id" :connection="item" :now="now" />
        </ul>
      </section>
      <AddConnection v-if="application" />
    </div>
  </ViewFrame>
</template>
