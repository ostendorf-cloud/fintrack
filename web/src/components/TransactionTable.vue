<script setup lang="ts">
// A read mostly table of transactions, shared by the transaction list, the project detail
// and the tax list. With `editable` each row gets an edit button.
import { GovueBadge, GovueButton } from '@ostendorf-cloud/govue'
import { useI18n } from 'vue-i18n'

import type { Transaction } from '../api/types'
import { counterparty, type Lookups } from '../lib/lookups'
import { useFormat } from '../lib/useFormat'

defineProps<{
  items: Transaction[]
  names: Lookups['names']
  editable?: boolean
}>()
defineEmits<{ edit: [transaction: Transaction] }>()

const { t } = useI18n()
const format = useFormat()
</script>

<template>
  <div class="overflow-x-auto">
    <table class="w-full text-left text-text">
      <caption class="sr-only">
        {{
          t('transactions.title')
        }}
      </caption>
      <thead class="border-b border-border-strong text-sm text-text-muted">
        <tr>
          <th scope="col" class="py-2 pr-4 font-medium">{{ t('transactions.columns.date') }}</th>
          <th scope="col" class="py-2 pr-4 font-medium">
            {{ t('transactions.columns.counterparty') }}
          </th>
          <th scope="col" class="py-2 pr-4 font-medium">
            {{ t('transactions.columns.category') }}
          </th>
          <th scope="col" class="py-2 pr-4 font-medium">{{ t('transactions.columns.project') }}</th>
          <th scope="col" class="py-2 pr-4 font-medium">{{ t('transactions.columns.tax') }}</th>
          <th scope="col" class="py-2 text-right font-medium">
            {{ t('transactions.columns.amount') }}
          </th>
          <th v-if="editable" scope="col" class="py-2 pl-4">
            <span class="sr-only">{{ t('transactions.columns.actions') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id" class="border-b border-border align-top">
          <td class="py-3 pr-4 whitespace-nowrap">{{ format.date(item.booking_date) }}</td>
          <th scope="row" class="py-3 pr-4 font-normal">
            <span class="font-medium">{{ counterparty(item) }}</span>
            <GovueBadge v-if="item.status === 'pending'" kind="warning" class="ml-2">
              {{ t('transactions.status.pending') }}
            </GovueBadge>
            <span class="block text-sm text-text-muted">{{ item.remittance }}</span>
            <span v-if="item.tag_ids.length > 0" class="block text-sm text-text-muted">
              {{ item.tag_ids.map((id) => names.tags.get(id) ?? id).join(', ') }}
            </span>
          </th>
          <td class="py-3 pr-4">
            {{ item.category_id ? (names.categories.get(item.category_id) ?? '') : '' }}
          </td>
          <td class="py-3 pr-4">
            {{ item.project_id ? (names.projects.get(item.project_id) ?? '') : '' }}
          </td>
          <td class="py-3 pr-4">
            <GovueBadge v-if="item.tax_flag" kind="info">
              {{ t('transactions.taxYear', { year: item.tax_flag.tax_year }) }}
            </GovueBadge>
          </td>
          <td class="py-3 text-right tabular-nums whitespace-nowrap">
            {{ format.money(item.amount, item.currency) }}
          </td>
          <td v-if="editable" class="py-3 pl-4 text-right">
            <GovueButton
              variant="quiet"
              :aria-label="
                t('transactions.edit.open', {
                  name: counterparty(item) || item.remittance,
                })
              "
              @click="$emit('edit', item)"
            >
              {{ t('transactions.edit.button') }}
            </GovueButton>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
