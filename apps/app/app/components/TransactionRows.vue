<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script
  setup
  lang="ts"
  generic="
    Row extends Pick<
      Transaction,
      'id' | 'account_name' | 'booking_date' | 'amount' | 'currency' | 'counterparty_name' | 'purpose'
    > & {
      source?: Transaction['source']
      category_id?: Transaction['category_id']
      suggestion?: Transaction['suggestion']
      counted_amount?: string
    }
  "
>
import type { Transaction } from '@cashflut/api-client'

// Transactions, newest first, with the button that loads the next page. The label names the list. A
// row that did not come from a bank says so. With `editable`, a row entered by hand can be changed
// and deleted. A booked transaction has a category, which is a button, and may have a suggested one.
// A pending row has no source and no category. A row behind a figure of the statistics shows what counts, and what was booked
// when that differs.
defineProps<{
  items: Row[]
  label: string
  more?: boolean
  busy?: boolean
  showAccount?: boolean
  editable?: boolean
}>()
const emit = defineEmits<{ more: []; edit: [item: Row]; remove: [item: Row]; categorize: [id: string] }>()
const { t } = useI18n()
const { name } = useCategories()
const { day, signedMoney } = useFormat()

const list = useTemplateRef('list')
const rows = new Map<string, HTMLElement>()
function keepRow(id: string, element: unknown) {
  if (element instanceof HTMLElement) rows.set(id, element)
  else rows.delete(id)
}

/**
 * The buttons of a suggestion go away after a choice. The category of the row takes the focus, else
 * the row. A choice can also take the row off the list, or the last row and the list with it.
 */
async function focusAfterChoice(id: string) {
  await nextTick()
  const row = rows.get(id)
  const target =
    row?.querySelector<HTMLElement>('[data-category]') ??
    row ??
    list.value ??
    document.querySelector<HTMLElement>('#main h1')
  target?.focus()
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <ul
      ref="list"
      tabindex="-1"
      class="divide-y overflow-hidden rounded-lg border bg-card outline-none focus-visible:ring-2 focus-visible:ring-ring"
      :aria-label="label"
    >
      <li
        v-for="item in items"
        :key="item.id"
        :ref="(element) => keepRow(item.id, element)"
        tabindex="-1"
        class="flex items-start justify-between gap-4 p-4 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
      >
        <div class="flex min-w-0 flex-col gap-0.5">
          <p class="font-medium break-words">
            {{ item.counterparty_name || t('transactions.noCounterparty') }}
          </p>
          <p v-if="item.purpose" class="text-sm break-words text-muted-foreground">{{ item.purpose }}</p>
          <p class="text-xs break-words text-muted-foreground">
            <time :datetime="item.booking_date">{{ day(item.booking_date) }}</time>
            <template v-if="showAccount"> · {{ item.account_name }}</template>
          </p>
          <UiButton
            v-if="item.category_id !== undefined"
            data-category
            variant="outline"
            size="sm"
            class="mt-1.5 h-auto max-w-full self-start py-1 text-left whitespace-normal max-md:min-h-11"
            @click="emit('categorize', item.id)"
          >
            <span class="sr-only">{{ t('category.of') }}</span>
            {{ name(item.category_id) }}
            <span class="sr-only">
              {{ item.counterparty_name || t('transactions.noCounterparty') }}, {{ day(item.booking_date) }}
            </span>
          </UiButton>
          <CategorySuggestion :transaction="item" :done="() => focusAfterChoice(item.id)" />
          <p v-if="item.source && item.source !== 'bank'">
            <UiBadge variant="secondary">{{ t(`transactionSource.${item.source}`) }}</UiBadge>
          </p>
          <div v-if="editable && item.source === 'manual'" class="mt-1 flex flex-wrap gap-2">
            <UiButton
              variant="outline"
              size="sm"
              class="max-md:h-11"
              :aria-label="
                t('transactions.editName', {
                  name: item.counterparty_name || item.purpose,
                  date: day(item.booking_date),
                })
              "
              @click="emit('edit', item)"
            >
              {{ t('transactions.edit') }}
            </UiButton>
            <UiButton
              variant="outline"
              size="sm"
              class="max-md:h-11"
              :aria-label="
                t('transactions.removeName', {
                  name: item.counterparty_name || item.purpose,
                  date: day(item.booking_date),
                })
              "
              @click="emit('remove', item)"
            >
              {{ t('transactions.remove') }}
            </UiButton>
          </div>
        </div>
        <div class="flex shrink-0 flex-col items-end gap-0.5">
          <p class="font-semibold tabular-nums">
            {{ signedMoney(item.counted_amount ?? item.amount, item.currency) }}
          </p>
          <p
            v-if="item.counted_amount !== undefined && !sameAmount(item.counted_amount, item.amount)"
            class="text-xs text-muted-foreground tabular-nums"
          >
            {{ t('statistics.booked', { amount: signedMoney(item.amount, item.currency) }) }}
          </p>
        </div>
      </li>
    </ul>
    <UiButton
      v-if="more"
      variant="outline"
      class="self-center max-md:h-11"
      :disabled="busy"
      @click="emit('more')"
    >
      {{ t('transactions.more') }}
    </UiButton>
  </div>
</template>
