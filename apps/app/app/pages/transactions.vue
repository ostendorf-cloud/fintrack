<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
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
const space = field('space_id')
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
const pendingRows = computed(() => pending.data.value?.items ?? [])
const status = computed(() =>
  pickTransactionsStatus(
    { status: transactions.status.value, count: rows.value.length },
    { status: pending.status.value, count: pendingRows.value.length },
  ),
)
const hasPending = computed(() => pendingRows.value.length > 0 || !!pending.error.value)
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

    <PendingRows
      :items="pendingRows"
      :failed="!!pending.error.value"
      show-account
      @retry="pending.refetch()"
    />
    <section v-if="rows.length > 0" class="flex flex-col gap-3">
      <h2 v-if="hasPending" class="font-semibold">{{ t('transactions.booked') }}</h2>
      <TransactionRows
        :items="rows"
        :label="t('transactions.booked')"
        :more="transactions.hasNextPage.value"
        :busy="transactions.asyncStatus.value === 'loading'"
        show-account
        @more="transactions.loadNextPage()"
      />
    </section>
  </ViewFrame>
</template>
