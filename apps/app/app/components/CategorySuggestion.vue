<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'

// The category that the model suggests for a transaction, with what a person can do with it. A row
// without one shows nothing.
const props = defineProps<{
  transaction: Pick<Transaction, 'id' | 'booking_date' | 'counterparty_name'> & {
    suggestion?: Transaction['suggestion']
  }
  // A prop, not an event: the choice can take the row off the list, and a component that is gone
  // emits nothing.
  done: () => void
}>()
const { t } = useI18n()
const { name } = useCategories()
const { day } = useFormat()
const notify = useNotify()
const { acceptSuggestion, dismissSuggestion } = useMutations()

const busy = computed(() => acceptSuggestion.isLoading.value || dismissSuggestion.isLoading.value)
const which = computed(() => ({
  name: props.transaction.counterparty_name || t('transactions.noCounterparty'),
  date: day(props.transaction.booking_date),
}))

async function accept(categoryId: string) {
  try {
    await acceptSuggestion.mutateAsync({ id: props.transaction.id, categoryId })
    notify.success(t('category.saved'))
    props.done()
  } catch (error) {
    notify.failure(error)
  }
}

async function dismiss() {
  try {
    await dismissSuggestion.mutateAsync(props.transaction.id)
    notify.success(t('category.suggestion.dismissed'))
    props.done()
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <div v-if="transaction.suggestion" class="mt-1.5 flex flex-col gap-1.5">
    <p class="text-sm break-words">
      {{ t('category.suggestion.text', { category: name(transaction.suggestion.category_id) }) }}
    </p>
    <div class="flex flex-wrap gap-2">
      <UiButton
        size="sm"
        class="max-md:h-11"
        :aria-label="t('category.suggestion.acceptName', which)"
        :disabled="busy"
        @click="accept(transaction.suggestion.category_id)"
      >
        {{ t('category.suggestion.accept') }}
      </UiButton>
      <UiButton
        variant="outline"
        size="sm"
        class="max-md:h-11"
        :aria-label="t('category.suggestion.dismissName', which)"
        :disabled="busy"
        @click="dismiss"
      >
        {{ t('category.suggestion.dismiss') }}
      </UiButton>
    </div>
  </div>
</template>
