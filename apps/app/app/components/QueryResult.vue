<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A query that ran for a question: what it asked for, its result and the links to the transactions.
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{ query: ConversationQuery }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money, signedMoney, percent, day, monthName, count } = useFormat()
const view = computed<StatisticsView>(() => (props.query.view === 'household' ? 'household' : 'person'))
const { name } = useStatisticsCategoryName(view)

const sums = computed(() => ['category_sums', 'compare_periods'].includes(props.query.tool))
const compared = computed(() => props.query.tool === 'compare_periods')

const span = (from: string, to: string, format: (value: string) => string) =>
  from === to ? format(from) : t('statistics.span', { from: format(from), to: format(to) })

// What the query was about, in one line below its name.
const about = computed(() => {
  const { tool, from, to, compare_from, compare_to, text, category_ids } = props.query
  const parts: string[] = []
  if (tool === 'search_transactions') {
    parts.push(t('questions.query.searched', { text }))
    if (from) parts.push(t('questions.query.since', { date: day(from) }))
    if (to) parts.push(t('questions.query.until', { date: day(to) }))
  } else {
    parts.push(t(`questions.query.view.${view.value}`))
    if (from) parts.push(span(from, to, monthName))
    if (compare_from) {
      parts.push(t('questions.query.comparedWith', { when: span(compare_from, compare_to, monthName) }))
    }
    if (category_ids.length > 0) parts.push(name(category_ids))
  }
  if (props.query.space_id && tool !== 'contracts') parts.push(t('statistics.list.personalOnly'))
  return parts.join(' · ')
})

const sides = ['income', 'spending', 'remaining', 'saved'] as const

interface Row {
  key: string
  label: string
  sub: boolean
  currency: string
  figure: string
  value: Schemas['QueryFigure']
  category: { category_ids: string[] } | null
}

const totals = computed<Row[]>(() =>
  props.query.totals.flatMap((total) =>
    sides.map((figure) => ({
      key: `${total.currency} ${figure}`,
      label: t(`statistics.figure.${figure}`),
      sub: false,
      currency: total.currency,
      figure,
      value: total[figure],
      category: null,
    })),
  ),
)

const categories = computed<Row[]>(() =>
  props.query.categories.map((row) => ({
    key: `${row.currency} ${row.side} ${row.is_main} ${row.category_ids.join()}`,
    label:
      row.side === 'spending'
        ? name(row.category_ids)
        : `${name(row.category_ids)} (${t(`statistics.figure.${row.side}`)})`,
    sub: !row.is_main,
    currency: row.currency,
    figure: row.side,
    value: row,
    category: row,
  })),
)

const tables = computed(() =>
  [
    { id: 'totals', caption: t('questions.query.totals'), rows: totals.value },
    { id: 'categories', caption: t('questions.query.categories'), rows: categories.value },
  ].filter((table) => table.rows.length > 0),
)

const contractSums = [
  ['fixedPerMonth', 'fixed_per_month'],
  ['fixedPerYear', 'fixed_per_year'],
  ['savingPerMonth', 'saving_per_month'],
  ['savingPerYear', 'saving_per_year'],
  ['expected', 'expected'],
] as const

const beforeLabel = (label: string) => `${label}, ${t('questions.query.before')}`

const nothing = computed(() => {
  const { totals, categories, contracts, transactions, search_totals } = props.query
  return [totals, categories, contracts, transactions, search_totals].every((list) => list.length === 0)
})
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3 rounded-lg border bg-card p-4">
    <div class="flex flex-col gap-1">
      <h3 class="font-medium">{{ t(`questions.query.tool.${query.tool}`) }}</h3>
      <p class="text-sm break-words text-muted-foreground">{{ about }}</p>
    </div>
    <p v-if="nothing" class="text-sm">{{ t('questions.query.nothing') }}</p>

    <template v-if="sums">
      <table v-for="table in tables" :key="table.id" class="w-full table-fixed text-sm">
        <caption class="pb-1 text-left font-medium">
          {{
            table.caption
          }}
        </caption>
        <thead class="sr-only">
          <tr>
            <th scope="col">{{ t('questions.query.name') }}</th>
            <th scope="col">{{ t('questions.query.amount') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y">
          <tr v-for="row in table.rows" :key="row.key">
            <th
              scope="row"
              class="py-1.5 pr-2 text-left align-top font-normal break-words"
              :class="{ 'pl-4': row.sub }"
            >
              {{ row.label }}
            </th>
            <td class="py-1.5 text-right align-top break-words">
              <QueryAmount
                :amount="row.value.amount"
                :currency="row.currency"
                :label="row.label"
                :to="sumLink(query, row.currency, row.figure, row.category)"
              />
              <p v-if="compared && row.value.compared !== null" class="text-muted-foreground">
                {{ t('questions.query.before') }}
                <QueryAmount
                  :amount="row.value.compared"
                  :currency="row.currency"
                  :label="beforeLabel(row.label)"
                  :to="sumLink(query, row.currency, row.figure, row.category, true)"
                />
              </p>
              <p v-if="compared && row.value.difference !== null" class="text-muted-foreground tabular-nums">
                {{ signedMoney(row.value.difference, row.currency) }}
                <template v-if="row.value.change_percent !== null">
                  ({{ percent(row.value.change_percent) }})
                </template>
              </p>
            </td>
          </tr>
        </tbody>
      </table>
    </template>

    <template v-else-if="query.tool === 'contracts'">
      <dl v-for="sum in query.contract_totals" :key="sum.currency" class="flex flex-col gap-1 text-sm">
        <div v-for="[label, field] in contractSums" :key="field" class="flex justify-between gap-2">
          <dt>{{ t(`contracts.sums.${label}`) }}</dt>
          <dd class="tabular-nums">{{ money(sum[field], sum.currency) }}</dd>
        </div>
      </dl>
      <ul v-if="query.contracts.length > 0" class="divide-y text-sm">
        <li
          v-for="(contract, index) in query.contracts"
          :key="index"
          class="flex justify-between gap-2 py-1.5"
        >
          <div class="min-w-0">
            <p class="break-words">{{ contract.name }}</p>
            <p class="text-muted-foreground">
              {{ t(`contracts.interval.${contract.interval}`) }} ·
              {{ t('contracts.nextDue', { date: day(contract.next_due) }) }}
            </p>
          </div>
          <span class="shrink-0 tabular-nums">{{ money(contract.amount, contract.currency) }}</span>
        </li>
      </ul>
      <p>
        <NuxtLink
          :to="localePath('/contracts')"
          class="inline-flex min-h-6 items-center text-sm underline underline-offset-4 max-md:min-h-11"
        >
          {{ t('questions.query.toContracts') }}
        </NuxtLink>
      </p>
    </template>

    <template v-else>
      <div v-if="query.search_totals.length > 0" class="flex flex-col gap-1 text-sm">
        <p v-for="total in query.search_totals" :key="total.currency" class="font-medium">
          {{
            t('questions.query.matching', { count: count(total.count) }, total.count) +
            ' ' +
            t('questions.query.spent', { amount: money(total.spent, total.currency) })
          }}
          <template v-if="total.received !== '0'">
            {{ t('questions.query.received', { amount: money(total.received, total.currency) }) }}
          </template>
          <template v-if="total.saved !== '0'">
            {{ t('questions.query.saved', { amount: money(total.saved, total.currency) }) }}
          </template>
        </p>
        <p class="text-muted-foreground">{{ t('questions.query.matchingNote') }}</p>
      </div>
      <ul v-if="query.transactions.length > 0" class="divide-y text-sm">
        <li v-for="item in query.transactions" :key="item.id" class="flex justify-between gap-2 py-1.5">
          <div class="min-w-0">
            <p class="break-words">{{ item.counterparty_name || t('transactions.noCounterparty') }}</p>
            <p class="break-words text-muted-foreground">{{ day(item.booking_date) }} · {{ item.purpose }}</p>
          </div>
          <span class="shrink-0 tabular-nums">{{ signedMoney(item.amount, item.currency) }}</span>
        </li>
      </ul>
      <p>
        <NuxtLink
          :to="localePath(searchLink(query))"
          class="inline-flex min-h-6 items-center text-sm underline underline-offset-4 max-md:min-h-11"
        >
          {{ t('questions.query.toTransactions') }}
        </NuxtLink>
      </p>
    </template>

    <p v-if="query.truncated" class="text-sm text-muted-foreground">{{ t('questions.query.truncated') }}</p>
  </section>
</template>
