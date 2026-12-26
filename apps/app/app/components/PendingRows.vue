<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { PendingTransaction } from '@cashflut/api-client'

// What the banks have announced and not booked. Without entries and without a failed read there is
// no section.
const props = defineProps<{ items: PendingTransaction[]; failed: boolean; showAccount?: boolean }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const id = useId()

const rows = computed(() => props.items.map((item) => ({ ...item, booking_date: item.date })))
</script>

<template>
  <section v-if="items.length > 0 || failed" :aria-labelledby="id" class="flex flex-col gap-3">
    <div class="flex flex-col gap-1">
      <h2 :id="id" class="font-semibold">{{ t('transactions.pending.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('transactions.pending.text') }}</p>
    </div>
    <UiAlert v-if="failed" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t('transactions.pending.failed') }}</p>
        <UiButton variant="outline" size="sm" class="mt-3 max-md:h-11" @click="emit('retry')">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <TransactionRows
      v-if="rows.length > 0"
      :items="rows"
      :label="t('transactions.pending.title')"
      :show-account="showAccount"
    />
  </section>
</template>
