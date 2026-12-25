<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('transactions.title') })

// The filters live in the address, so a reload and a shared link show the same list.
const filters = computed(() => parseFilters(route.query))
function change(part: Partial<TransactionFilters>) {
  void router.replace({ query: filterQuery({ ...filters.value, ...part }) })
}
const field = (name: keyof TransactionFilters) =>
  computed({ get: () => filters.value[name], set: (value: string) => change({ [name]: value }) })
const account = field('account_id')
const from = field('from')
const to = field('to')

// The search waits until the person pauses.
const search = ref(filters.value.q)
let timer: ReturnType<typeof setTimeout> | undefined
watch(search, (value) => {
  clearTimeout(timer)
  if (value !== filters.value.q) timer = setTimeout(() => change({ q: value }), 300)
})
watch(
  () => filters.value.q,
  (value) => (search.value = value),
)
onUnmounted(() => clearTimeout(timer))

const transactions = useTransactionsQuery(filters)
const accounts = useAccountsQuery()
const rows = computed(() => transactions.data.value?.pages.flatMap((page) => page.items) ?? [])
const pending = usePendingQuery(filters)
// Pending entries have no category, so a filter by category leaves them out.
const byCategory = computed(() => !!(filters.value.category_id || filters.value.unsorted))
const pendingRows = computed(() => (byCategory.value ? [] : (pending.data.value?.items ?? [])))
const pendingFailed = computed(() => !byCategory.value && !!pending.error.value)
const status = computed(() =>
  pickTransactionsStatus(
    { status: transactions.status.value, count: rows.value.length },
    { status: pending.status.value, count: pendingRows.value.length },
  ),
)
const hasPending = computed(() => pendingRows.value.length > 0 || pendingFailed.value)
function retry() {
  void transactions.refetch()
  void pending.refetch()
}
const filtered = computed(() => isFiltered(filters.value))

const accountOptions = computed(() => [
  { value: '', label: t('transactions.filter.allAccounts') },
  ...(accounts.data.value?.items ?? []).map((item) => ({ value: item.id, label: item.name })),
])
const spaceOptions = computed(() => [
  { value: '', label: t('transactions.filter.allSpaces') },
  { value: session.me?.personal_space_id ?? '', label: t('accounts.personal') },
  // A household has the id of its space.
  ...(session.me?.household ? [{ value: session.me.household.id, label: session.me.household.name }] : []),
])

const { items: categories, inSpace, label } = useCategories()
// A category belongs to one area, so its filter does not survive a change to another one.
const space = computed({
  get: () => filters.value.space_id,
  set: (value: string) => {
    const chosen = categories.value.find((item) => item.id === filters.value.category_id)
    const elsewhere = value !== '' && chosen !== undefined && chosen.space_id !== value
    change(elsewhere ? { space_id: value, category_id: '' } : { space_id: value })
  },
})
const correcting = ref<Transaction | null>(null)
const category = computed({
  get: () => (filters.value.unsorted ? 'unsorted' : filters.value.category_id),
  set: (value: string) =>
    change(
      value === 'unsorted' ? { unsorted: 'true', category_id: '' } : { unsorted: '', category_id: value },
    ),
})
// With a household, two spaces have categories of the same name, so each one names its space.
const categoryChoices = computed(() => {
  const spaces = spaceOptions.value.filter((option) => option.value !== '')
  const shown = spaces.filter((option) => !filters.value.space_id || option.value === filters.value.space_id)
  return [
    { value: '', label: t('transactions.filter.allCategories') },
    { value: 'unsorted', label: t('category.unsorted') },
    ...shown.flatMap((space) =>
      categoryOptions(inSpace(space.value), label).map((option) => ({
        value: option.value,
        label: session.me?.household ? `${space.label}: ${option.label}` : option.label,
      })),
    ),
  ]
})

function reset() {
  search.value = ''
  void router.replace({ query: {} })
}
</script>

<template>
  <ViewFrame
    :title="t('transactions.title')"
    :status="status"
    :error="transactions.error.value"
    :empty-title="filtered ? t('transactions.empty.filtered.title') : t('transactions.empty.none.title')"
    :empty-text="filtered ? t('transactions.empty.filtered.text') : t('transactions.empty.none.text')"
    @retry="retry"
  >
    <template #filters>
      <form
        role="search"
        :aria-label="t('transactions.filter.label')"
        class="grid grid-cols-2 gap-3 lg:grid-cols-4"
        @submit.prevent="change({ q: search })"
      >
        <TextField
          v-model="search"
          class="col-span-2"
          type="search"
          :label="t('transactions.filter.search')"
          :maxlength="200"
        />
        <SelectField
          v-model="account"
          class="col-span-2 sm:col-span-1"
          :label="t('transactions.filter.account')"
          :options="accountOptions"
        />
        <SelectField
          v-model="space"
          class="col-span-2 sm:col-span-1"
          :label="t('transactions.filter.space')"
          :options="spaceOptions"
        />
        <SelectField
          v-model="category"
          class="col-span-2"
          :label="t('transactions.filter.category')"
          :options="categoryChoices"
        />
        <TextField v-model="from" type="date" :label="t('transactions.filter.from')" />
        <TextField v-model="to" type="date" :label="t('transactions.filter.to')" />
        <div v-if="filtered" class="col-span-2 flex items-end">
          <UiButton type="button" variant="ghost" class="max-md:h-11" @click="reset">
            {{ t('transactions.filter.reset') }}
          </UiButton>
        </div>
      </form>
    </template>
    <template #empty-action>
      <UiButton v-if="filtered" variant="outline" class="max-md:h-11" @click="reset">
        {{ t('transactions.filter.reset') }}
      </UiButton>
      <UiButton v-else as-child class="max-md:h-11">
        <NuxtLink :to="localePath('/bank-access')">{{ t('accounts.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <PendingRows :items="pendingRows" :failed="pendingFailed" show-account @retry="pending.refetch()" />
    <section v-if="rows.length > 0" class="flex flex-col gap-3">
      <h2 v-if="hasPending" class="font-semibold">{{ t('transactions.booked') }}</h2>
      <TransactionRows
        :items="rows"
        :label="t('transactions.booked')"
        :more="transactions.hasNextPage.value"
        :busy="transactions.asyncStatus.value === 'loading'"
        show-account
        @more="transactions.loadNextPage()"
        @categorize="correcting = rows.find((row) => row.id === $event) ?? null"
      />
    </section>

    <template #dialogs>
      <CategoryFlow v-model:transaction="correcting" />
    </template>
  </ViewFrame>
</template>
