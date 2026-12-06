<script setup lang="ts">
// The transaction list with filters and search, and the edit dialog for category,
// project, tax flag, tags and "create a rule from this transaction". The filters apply
// on submit, so a search sends one request, not one per key.
import {
  GovueButton,
  GovueCheckbox,
  GovueEmptyState,
  GovueField,
  GovueInput,
  GovuePage,
  GovueSelect,
} from '@ostendorf-cloud/govue'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import type { Transaction, TransactionFilter, TransactionStatus } from '../api/types'
import LoadState from '../components/LoadState.vue'
import TransactionEditDialog from '../components/TransactionEditDialog.vue'
import TransactionTable from '../components/TransactionTable.vue'
import { loadLookups } from '../lib/lookups'
import { isDecimal } from '../lib/money'
import { useLoad } from '../lib/useLoad'

/** A select cannot hold the empty string as a value, so "any" gets a marker. */
const ANY = '__any__'
const PAGE_SIZE = 100

const { t } = useI18n()
const api = useApi()

const form = reactive({
  q: '',
  account: ANY,
  category: ANY,
  project: ANY,
  status: ANY,
  from: '',
  to: '',
  minAmount: '',
  maxAmount: '',
  taxOnly: false,
})
const applied = ref<TransactionFilter>({ limit: PAGE_SIZE })

const lookups = useLoad(() => loadLookups(api))

const list = useLoad(async () => {
  const page = await api.listTransactions(applied.value)
  return { items: page.items, next: page.next_cursor }
})

const loadingMore = ref(false)
const moreFailed = ref(false)

async function loadMore(): Promise<void> {
  const current = list.data.value
  if (current?.next === undefined) {
    return
  }
  loadingMore.value = true
  moreFailed.value = false
  try {
    const page = await api.listTransactions({ ...applied.value, cursor: current.next })
    list.data.value = { items: [...current.items, ...page.items], next: page.next_cursor }
  } catch {
    moreFailed.value = true
  } finally {
    loadingMore.value = false
  }
}

const amountError = (text: string) =>
  text.trim() !== '' && !isDecimal(text.trim()) ? t('transactions.filter.amountInvalid') : undefined
const dateError = (text: string) =>
  text !== '' && !/^\d{4}-\d{2}-\d{2}$/.test(text)
    ? t('transactions.filter.dateInvalid')
    : undefined
const fromError = computed(() => dateError(form.from.trim()))
const toError = computed(() => dateError(form.to.trim()))
const minError = computed(() => amountError(form.minAmount))
const maxError = computed(() => amountError(form.maxAmount))

function buildFilter(): TransactionFilter {
  const filter: TransactionFilter = { limit: PAGE_SIZE }
  if (form.q.trim() !== '') filter.q = form.q.trim()
  if (form.account !== ANY) filter.account_id = form.account
  if (form.category !== ANY) filter.category_id = form.category
  if (form.project !== ANY) filter.project_id = form.project
  if (form.status !== ANY) filter.status = form.status as TransactionStatus
  if (form.from !== '') filter.from = form.from
  if (form.to !== '') filter.to = form.to
  if (form.minAmount.trim() !== '') filter.min_amount = form.minAmount.trim()
  if (form.maxAmount.trim() !== '') filter.max_amount = form.maxAmount.trim()
  if (form.taxOnly) filter.tax_flag = true
  return filter
}

function apply(): void {
  if (minError.value || maxError.value || fromError.value || toError.value) {
    return
  }
  applied.value = buildFilter()
  void list.reload()
}

function reset(): void {
  Object.assign(form, {
    q: '',
    account: ANY,
    category: ANY,
    project: ANY,
    status: ANY,
    from: '',
    to: '',
    minAmount: '',
    maxAmount: '',
    taxOnly: false,
  })
  apply()
}

const withAny = (items: { id: string; name: string }[]) => [
  { value: ANY, label: t('transactions.filter.any') },
  ...items.map((item) => ({ value: item.id, label: item.name })),
]
const accountOptions = computed(() => withAny(lookups.data.value?.accounts ?? []))
const categoryOptions = computed(() => withAny(lookups.data.value?.categories ?? []))
const projectOptions = computed(() => withAny(lookups.data.value?.projects ?? []))
const statusOptions = computed(() => [
  { value: ANY, label: t('transactions.filter.any') },
  { value: 'booked', label: t('transactions.status.booked') },
  { value: 'pending', label: t('transactions.status.pending') },
])

const editing = ref<Transaction | null>(null)
const editOpen = ref(false)

function edit(transaction: Transaction): void {
  editing.value = transaction
  editOpen.value = true
}

/** The saved row replaces the listed one in place. A filter the row no longer meets
 *  shows it until the next search, which keeps the table from jumping under the cursor. */
function saved(transaction: Transaction): void {
  const current = list.data.value
  if (current) {
    list.data.value = {
      ...current,
      items: current.items.map((item) => (item.id === transaction.id ? transaction : item)),
    }
  }
}
</script>

<template>
  <GovuePage width="shell" :title="t('transactions.title')" :lead="t('transactions.lead')">
    <LoadState
      :loading="lookups.loading.value"
      :failed="lookups.failed.value"
      :request-id="lookups.requestId.value"
      @retry="lookups.reload"
    >
      <form
        class="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4"
        role="search"
        :aria-label="t('transactions.filter.label')"
        novalidate
        @submit.prevent="apply"
      >
        <GovueField :label="t('transactions.filter.search')" class="lg:col-span-2">
          <GovueInput v-model="form.q" type="search" />
        </GovueField>
        <GovueField :label="t('transactions.filter.account')">
          <GovueSelect v-model="form.account" :options="accountOptions" />
        </GovueField>
        <GovueField :label="t('transactions.filter.status')">
          <GovueSelect v-model="form.status" :options="statusOptions" />
        </GovueField>
        <GovueField :label="t('transactions.filter.category')">
          <GovueSelect v-model="form.category" :options="categoryOptions" />
        </GovueField>
        <GovueField :label="t('transactions.filter.project')">
          <GovueSelect v-model="form.project" :options="projectOptions" />
        </GovueField>
        <GovueField
          :label="t('transactions.filter.from')"
          :hint="t('transactions.filter.dateHint')"
          :error="fromError"
        >
          <GovueInput v-model="form.from" inputmode="numeric" />
        </GovueField>
        <GovueField
          :label="t('transactions.filter.to')"
          :hint="t('transactions.filter.dateHint')"
          :error="toError"
        >
          <GovueInput v-model="form.to" inputmode="numeric" />
        </GovueField>
        <GovueField :label="t('transactions.filter.minAmount')" :error="minError">
          <GovueInput v-model="form.minAmount" inputmode="decimal" />
        </GovueField>
        <GovueField :label="t('transactions.filter.maxAmount')" :error="maxError">
          <GovueInput v-model="form.maxAmount" inputmode="decimal" />
        </GovueField>
        <div class="flex items-end">
          <GovueCheckbox v-model="form.taxOnly" :label="t('transactions.filter.taxOnly')" />
        </div>
        <div class="flex items-end gap-2">
          <GovueButton type="submit" variant="primary">
            {{ t('transactions.filter.apply') }}
          </GovueButton>
          <GovueButton variant="quiet" @click="reset">
            {{ t('transactions.filter.reset') }}
          </GovueButton>
        </div>
      </form>

      <LoadState
        :loading="list.loading.value"
        :failed="list.failed.value"
        :request-id="list.requestId.value"
        @retry="list.reload"
      >
        <template v-if="list.data.value && lookups.data.value">
          <p v-if="lookups.data.value.cut" class="mb-4 text-sm text-text-muted">
            {{ t('shared.lookupsCut') }}
          </p>
          <GovueEmptyState
            v-if="list.data.value.items.length === 0"
            :title="t('transactions.empty.title')"
            :description="t('transactions.empty.description')"
          />
          <template v-else>
            <TransactionTable
              :items="list.data.value.items"
              :names="lookups.data.value.names"
              editable
              @edit="edit"
            />
            <div v-if="list.data.value.next" class="mt-4 flex items-center gap-4">
              <GovueButton
                variant="secondary"
                :loading="loadingMore"
                :loading-label="t('transactions.loadingMore')"
                @click="loadMore"
              >
                {{ t('transactions.loadMore') }}
              </GovueButton>
              <p v-if="moreFailed" role="alert" class="text-danger-text">
                {{ t('transactions.loadMoreError') }}
              </p>
            </div>
          </template>
        </template>
      </LoadState>

      <TransactionEditDialog
        v-if="lookups.data.value"
        v-model:open="editOpen"
        :transaction="editing"
        :lookups="lookups.data.value"
        @saved="saved"
      />
    </LoadState>
  </GovuePage>
</template>
