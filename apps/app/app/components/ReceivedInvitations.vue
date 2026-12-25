<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { ReceivedInvitation } from '@fintrack/api-client'

// The invitations to the person, with accept and decline.
defineProps<{ items: ReceivedInvitation[] }>()
const { t } = useI18n()
const { dateTime } = useFormat()
const notify = useNotify()
const { acceptInvitation, declineInvitation } = useMutations()

async function accept(invitation: ReceivedInvitation) {
  try {
    await acceptInvitation.mutateAsync(invitation.id)
    notify.success(t('household.received.accepted', { name: invitation.household_name }))
  } catch (error) {
    notify.failure(error)
  }
}

async function decline(invitation: ReceivedInvitation) {
  try {
    await declineInvitation.mutateAsync(invitation.id)
    notify.success(t('household.received.declined', { name: invitation.household_name }))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <section v-if="items.length > 0" aria-labelledby="received-title" class="flex flex-col gap-3">
    <h2 id="received-title" class="font-semibold">{{ t('household.received.title') }}</h2>
    <ul class="divide-y rounded-lg border bg-card">
      <li v-for="item in items" :key="item.id" class="flex flex-wrap items-center justify-between gap-3 p-4">
        <div class="min-w-0">
          <p class="font-medium break-words">{{ item.household_name }}</p>
          <p class="text-sm break-words text-muted-foreground">
            {{
              t('household.received.from', {
                name: item.invited_by_name || item.invited_by_email,
                email: item.invited_by_email,
              })
            }}
          </p>
          <p class="text-sm text-muted-foreground">
            {{ t('household.invitations.until', { time: dateTime(item.expires_at) }) }}
          </p>
        </div>
        <div class="flex gap-2">
          <UiButton class="max-md:h-11" @click="accept(item)">
            {{ t('household.received.accept') }}
            <span class="sr-only">{{ item.household_name }}</span>
          </UiButton>
          <UiButton variant="outline" class="max-md:h-11" @click="decline(item)">
            {{ t('household.received.decline') }}
            <span class="sr-only">{{ item.household_name }}</span>
          </UiButton>
        </div>
      </li>
    </ul>
  </section>
</template>
