<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { TriangleAlert } from '@lucide/vue'
import type { Account } from '@cashflut/api-client'

// One account in the list: its balance and, for a household account, the own part of it.
const props = defineProps<{ account: Account; to: string; manager: string | null }>()
const { t } = useI18n()
const { money, percent, day } = useFormat()

const shared = computed(() => props.account.space.kind === 'household')
const broken = computed(
  () => props.account.connection_state === 'expired' || props.account.connection_state === 'revoked',
)
</script>

<template>
  <li class="relative flex flex-wrap items-start justify-between gap-x-4 gap-y-2 p-4 hover:bg-accent/50">
    <div class="flex min-w-0 flex-col gap-1">
      <h3 class="font-medium break-words">
        <!-- The link covers the row. -->
        <NuxtLink
          :to="to"
          class="rounded-sm outline-none after:absolute after:inset-0 focus-visible:ring-[3px] focus-visible:ring-ring/50"
          >{{ account.name }}</NuxtLink
        >
      </h3>
      <p class="text-sm text-muted-foreground">
        {{ t(`accountKind.${account.kind}`) }}
        <template v-if="manager"> · {{ t('accounts.managedBy', { name: manager }) }}</template>
      </p>
      <p v-if="broken" class="flex items-center gap-1.5 text-sm text-destructive">
        <TriangleAlert class="size-4" aria-hidden="true" />
        {{ t('accounts.consentEnded') }}
      </p>
    </div>
    <div class="flex flex-col items-end gap-1 text-right tabular-nums">
      <template v-if="account.balance">
        <p class="font-semibold">{{ money(account.balance.amount, account.currency) }}</p>
        <p class="text-xs text-muted-foreground">
          {{ t('accounts.asOf', { date: day(account.balance.as_of) }) }}
        </p>
      </template>
      <p v-else class="text-sm text-muted-foreground">{{ t('accounts.noBalance') }}</p>
      <template v-if="shared">
        <p class="text-sm">
          {{ t('accounts.ownShare', { percent: percent(account.my_share_percent) }) }}
          <template v-if="account.my_balance !== null">
            · {{ t('accounts.ownPart', { amount: money(account.my_balance, account.currency) }) }}
          </template>
        </p>
        <p v-if="!isZeroPercent(account.unassigned_percent)" class="text-sm text-muted-foreground">
          {{ t('accounts.unassigned', { percent: percent(account.unassigned_percent) }) }}
        </p>
      </template>
    </div>
  </li>
</template>
