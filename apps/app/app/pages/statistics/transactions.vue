<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'

// The transactions behind a figure of the statistics, each with what it counts.
const { t } = useI18n()
const route = useRoute()
const session = useSessionStore()
const { monthName } = useFormat()

const running = today().slice(0, 7)
const choice = computed(() => parseChoice(route.query, running, !!session.me?.household))
const filter = computed(() => parseFigure(route.query, choice.value.month))

// An address without a currency means the first one there is.
const statistics = useStatisticsQuery(choice, () => choice.value.currency === '')
const currency = computed(
  () => choice.value.currency || (statistics.data.value?.currencies[0]?.currency ?? ''),
)
const transactions = useStatisticsTransactionsQuery(() => ({
  view: choice.value.view,
  currency: currency.value,
  filter: filter.value,
}))
const rows = computed(
  () =>
    transactions.data.value?.pages.flatMap((page) =>
      page.items.map(({ transaction, counted_amount }) => ({
        ...transaction,
        // The list has no category button. A suggestion can still be accepted or dismissed.
        category_id: undefined,
        project_ids: undefined,
        counted_amount,
      })),
    ) ?? [],
)
const status = computed(() => {
  if (currency.value) return pickViewStatus(transactions.status.value, rows.value.length)
  return pickViewStatus(statistics.status.value, 0)
})

const { name } = useStatisticsCategoryName(() => choice.value.view)
const title = computed(() => {
  const { figure, from, to } = filter.value
  return t('statistics.list.title', {
    figure: figure === 'remaining' ? t('statistics.list.all') : t(`statistics.figure.${figure}`),
    when: from === to ? monthName(from) : t('statistics.span', { from: monthName(from), to: monthName(to) }),
  })
})
const subject = computed(() => {
  const { counterparty, category_id, unsorted, space_id } = filter.value
  let what: string | undefined
  if (counterparty) what = counterparty
  else if (unsorted) what = t('category.unsorted')
  else if (category_id.length > 0) what = name(category_id)
  // A link from an answer can leave the household accounts out. The list says so.
  if (space_id !== session.me?.personal_space_id) return what
  const personal = t('statistics.list.personalOnly')
  return what ? `${what} · ${personal}` : personal
})
useHead({ title })

const links = useStatisticsLinks(choice)
function retry() {
  if (currency.value) void transactions.refetch()
  else void statistics.refetch()
}
</script>

<template>
  <ViewFrame
    :title="title"
    :description="subject"
    :status="status"
    :error="transactions.error.value ?? statistics.error.value"
    :empty-title="t('statistics.list.empty.title')"
    :empty-text="t('statistics.list.empty.text')"
    @retry="retry"
  >
    <template #back>
      <p>
        <NuxtLink
          :to="links.page()"
          class="inline-flex min-h-6 items-center gap-1.5 text-sm underline-offset-4 hover:underline max-md:min-h-11"
        >
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('statistics.list.back') }}
        </NuxtLink>
      </p>
    </template>

    <TransactionRows
      :items="rows"
      :label="title"
      :more="transactions.hasNextPage.value"
      :busy="transactions.asyncStatus.value === 'loading'"
      show-account
      @more="transactions.loadNextPage()"
    />
  </ViewFrame>
</template>
