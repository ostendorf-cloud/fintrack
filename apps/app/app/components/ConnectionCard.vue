<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleCheck, CircleDashed, CircleX, Clock, TriangleAlert } from '@lucide/vue'
import type { BankConnection } from '@cashflut/api-client'

// One connection with its consent, its last sync and what can be done with it.
const props = defineProps<{ connection: BankConnection; now: number }>()
const { t } = useI18n()
const { dateTime, country } = useFormat()
const notify = useNotify()
const { syncConnection, removeConnection } = useMutations()
const consent = useConsent()
const id = useId()

const icons = { pending: CircleDashed, active: CircleCheck, expired: Clock, revoked: CircleX }
const blockedUntil = computed(() => syncBlockedUntil(props.connection, props.now))
const syncing = computed(() => isSyncing(props.connection))
const ending = computed(() => consentNotice(props.connection, props.now) === 'ending')

async function sync() {
  try {
    await syncConnection.mutateAsync(props.connection.id)
    notify.success(t('banks.connections.syncStarted', { bank: props.connection.bank_name }))
  } catch (error) {
    notify.failure(error)
  }
}

const removeOpen = ref(false)
async function remove() {
  try {
    await removeConnection.mutateAsync(props.connection.id)
    notify.success(t('banks.connections.removed', { bank: props.connection.bank_name }))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <li class="flex flex-col gap-3 p-4" :aria-labelledby="`${id}-name`">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="`${id}-name`" class="font-medium break-words">
        {{ connection.bank_name }}
        <span class="font-normal text-muted-foreground">{{ country(connection.bank_country) }}</span>
      </h3>
      <p
        class="flex items-center gap-1.5 text-sm font-medium"
        :class="{ 'text-destructive': connection.state === 'expired' || connection.state === 'revoked' }"
      >
        <component :is="icons[connection.state]" class="size-4" aria-hidden="true" />
        {{ t(`connectionState.${connection.state}`) }}
      </p>
    </div>
    <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[9rem_1fr]">
      <dt class="text-muted-foreground">{{ t('banks.connections.consentEnds') }}</dt>
      <dd>
        {{
          connection.consent_expires_at
            ? dateTime(connection.consent_expires_at)
            : t('banks.connections.noConsent')
        }}
      </dd>
      <dt class="text-muted-foreground">{{ t('banks.connections.lastSync') }}</dt>
      <dd>
        {{ connection.last_synced_at ? dateTime(connection.last_synced_at) : t('banks.connections.never') }}
      </dd>
      <template v-if="connection.next_scheduled_sync_at">
        <dt class="text-muted-foreground">{{ t('banks.connections.nextRun') }}</dt>
        <dd>
          {{
            Date.parse(connection.next_scheduled_sync_at) > now
              ? dateTime(connection.next_scheduled_sync_at)
              : t('banks.connections.nextRunSoon')
          }}
        </dd>
      </template>
      <template v-if="connection.last_run">
        <dt class="text-muted-foreground">{{ t('banks.connections.lastRun') }}</dt>
        <dd :class="{ 'text-destructive': connection.last_run.state === 'failed' }">
          {{ t(`syncState.${connection.last_run.state}`) }}
          <template v-if="connection.last_run.state === 'failed'">
            {{ t(syncErrorKey(connection.last_run.error_code)) }}
          </template>
          <template v-else-if="connection.last_run.state === 'succeeded'">
            {{ t('banks.connections.inserted', connection.last_run.inserted) }}
          </template>
        </dd>
      </template>
    </dl>
    <p
      v-if="ending && connection.consent_expires_at"
      class="flex items-start gap-2 rounded-md border p-3 text-sm font-medium"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      {{ t('banks.connections.ending', { time: dateTime(connection.consent_expires_at) }) }}
    </p>
    <div class="flex flex-wrap gap-2">
      <UiButton
        v-if="connection.state === 'active'"
        class="max-md:h-11"
        :disabled="!!blockedUntil || syncing || syncConnection.isLoading.value"
        :aria-describedby="blockedUntil ? `${id}-limit` : undefined"
        @click="sync"
      >
        {{ t('banks.connections.sync') }}
        <span class="sr-only">{{ connection.bank_name }}</span>
      </UiButton>
      <UiButton
        :variant="connection.state === 'active' ? 'outline' : 'default'"
        class="max-md:h-11"
        :disabled="consent.busy.value"
        @click="consent.start(connection.id)"
      >
        {{ connection.state === 'pending' ? t('banks.connections.give') : t('banks.connections.renew') }}
        <span class="sr-only">{{ connection.bank_name }}</span>
      </UiButton>
      <UiButton variant="outline" class="max-md:h-11" @click="removeOpen = true">
        {{ t('banks.connections.remove') }}
        <span class="sr-only">{{ connection.bank_name }}</span>
      </UiButton>
    </div>
    <p v-if="blockedUntil" :id="`${id}-limit`" class="text-sm text-muted-foreground">
      {{ t('banks.connections.limit', { time: dateTime(blockedUntil) }) }}
    </p>
    <ConfirmDialog
      v-model:open="removeOpen"
      :title="t('banks.connections.confirmTitle', { bank: connection.bank_name })"
      :description="t('banks.connections.confirmText')"
      :confirm-label="t('banks.connections.remove')"
      @confirm="remove"
    />
  </li>
</template>
