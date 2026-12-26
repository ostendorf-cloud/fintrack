<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The accounts of the chosen month with what each one counts.
defineProps<{ accounts: Schemas['NetWorthAccount'][]; currency: string }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money } = useFormat()
const heading = useId()
</script>

<template>
  <section v-if="accounts.length > 0" class="flex min-w-0 flex-col gap-3" :aria-labelledby="heading">
    <h2 :id="heading" class="font-semibold">{{ t('netWorth.accounts') }}</h2>
    <ul class="divide-y rounded-lg border">
      <li
        v-for="account in accounts"
        :key="account.id"
        class="relative flex flex-wrap items-center justify-between gap-x-4 gap-y-1 p-4 hover:bg-accent/50"
      >
        <div class="flex min-w-0 flex-col gap-1">
          <h3 class="font-medium break-words">
            <!-- The link covers the row. -->
            <NuxtLink
              :to="localePath(`/accounts/${account.id}`)"
              class="rounded-sm outline-none after:absolute after:inset-0 focus-visible:ring-[3px] focus-visible:ring-ring/50"
              >{{ account.name }}</NuxtLink
            >
          </h3>
          <p class="text-sm text-muted-foreground">{{ t(`accountKind.${account.kind}`) }}</p>
        </div>
        <p v-if="account.amount !== null" class="font-semibold tabular-nums">
          {{ money(account.amount, currency) }}
        </p>
        <p v-else class="text-sm text-muted-foreground">{{ t('netWorth.noBalance') }}</p>
      </li>
    </ul>
  </section>
</template>
