<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { UserPlus } from '@lucide/vue'
import type { Account } from '@fintrack/api-client'

const { t } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('accounts.title') })

const addOpen = ref(false)
const accounts = useAccountsQuery()
const received = useReceivedInvitationsQuery()

const items = computed(() => accounts.data.value?.items ?? [])
const status = useViewState(accounts, () => items.value.length)
const personal = computed(() => items.value.filter((account) => account.space.kind === 'personal'))
const shared = computed(() => items.value.filter((account) => account.space.kind === 'household'))
const invitations = computed(() => received.data.value?.items ?? [])

const groups = computed(() => [
  {
    id: 'personal',
    title: t('accounts.personal'),
    items: personal.value,
    empty: t('accounts.personalEmpty'),
  },
  ...(session.household || shared.value.length > 0
    ? [
        {
          id: 'household',
          title: session.household?.name ?? shared.value[0]?.space.name ?? '',
          items: shared.value,
          empty: t('accounts.householdEmpty'),
        },
      ]
    : []),
])

// The person who manages a household account is named when it is someone else.
const managerName = (account: Account) =>
  account.managed_by.user_id === session.me?.id ? null : account.managed_by.name || account.managed_by.email
</script>

<template>
  <ViewFrame
    :title="t('accounts.title')"
    :status="status"
    :error="accounts.error.value"
    :empty-title="t('accounts.empty.title')"
    :empty-text="t('accounts.empty.text')"
    @retry="accounts.refetch()"
  >
    <template v-if="status !== 'empty'" #actions>
      <UiButton class="max-md:h-11" @click="addOpen = true">{{ t('accounts.add.action') }}</UiButton>
    </template>
    <template #banner>
      <UiAlert v-if="invitations.length > 0">
        <UserPlus aria-hidden="true" />
        <UiAlertTitle>{{ t('accounts.invitation.title', invitations.length) }}</UiAlertTitle>
        <UiAlertDescription>
          <NuxtLink :to="localePath('/household')" class="inline-block py-1 underline underline-offset-4">
            {{ t('accounts.invitation.action') }}
          </NuxtLink>
        </UiAlertDescription>
      </UiAlert>
    </template>
    <template #empty-action>
      <div class="flex flex-wrap justify-center gap-2">
        <UiButton as-child class="max-md:h-11">
          <NuxtLink :to="localePath('/bank-access')">{{ t('accounts.empty.action') }}</NuxtLink>
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" @click="addOpen = true">
          {{ t('accounts.add.action') }}
        </UiButton>
      </div>
    </template>
    <template #dialogs>
      <AddAccount v-model:open="addOpen" />
    </template>

    <div class="flex flex-col gap-8">
      <p v-if="accounts.data.value?.more" class="text-sm text-muted-foreground">
        {{ t('accounts.truncated', { count: items.length }) }}
      </p>
      <section v-for="group in groups" :key="group.id" :aria-labelledby="`group-${group.id}`">
        <h2 :id="`group-${group.id}`" class="mb-2 font-semibold break-words">{{ group.title }}</h2>
        <ul v-if="group.items.length > 0" class="divide-y overflow-hidden rounded-lg border bg-card">
          <AccountRow
            v-for="account in group.items"
            :key="account.id"
            :account="account"
            :to="localePath(`/accounts/${account.id}`)"
            :manager="managerName(account)"
          />
        </ul>
        <p v-else class="text-sm text-muted-foreground">{{ group.empty }}</p>
      </section>
    </div>
  </ViewFrame>
</template>
