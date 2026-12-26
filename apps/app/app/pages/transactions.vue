<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'
import { skipReasonKey, type SelectionReport } from '~/utils/project'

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

// Several rows at once go into a project or out of one. Only rows that are shown stay selected.
const grouping = ref<Transaction | null>(null)
const projects = useProjectsQuery()
const selectable = computed(() => (projects.data.value?.items ?? []).some((item) => item.closed_at === null))
const selected = ref<string[]>([])
const selection = computed(() => rows.value.filter((row) => selected.value.includes(row.id)))
const allSelected = computed(() => rows.value.length > 0 && selection.value.length === rows.value.length)
function selectAll(on: boolean) {
  selected.value = on ? rows.value.map((row) => row.id) : []
}
const action = ref<'add' | 'remove'>('add')
const selectionOpen = ref(false)
function startSelection(chosen: 'add' | 'remove') {
  action.value = chosen
  selectionOpen.value = true
}
const reports = ref<SelectionReport[]>([])
function finished(stored: SelectionReport[]) {
  reports.value = stored
  selected.value = []
}
// A report ends the selection, and the button that opened the dialog is gone with it.
function focusAfterSelection(event: Event) {
  if (selection.value.length > 0) return
  event.preventDefault()
  const target = document.querySelector<HTMLElement>('#main [data-select-all]')
  ;(target ?? document.querySelector<HTMLElement>('#main h1'))?.focus()
}
watch(
  () => JSON.stringify(filters.value),
  () => {
    selected.value = []
    reports.value = []
  },
)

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
      <div role="status">
        <UiAlert v-if="reports.length > 0">
          <UiAlertDescription>
            <template v-for="(report, index) in reports" :key="index">
              <p>
                {{
                  t(
                    `projects.selection.${report.action}.done`,
                    { count: report.result.changed, name: report.project },
                    report.result.changed,
                  )
                }}
              </p>
              <p v-if="report.result.moved > 0">
                {{ t('projects.selection.moved', { count: report.result.moved }, report.result.moved) }}
              </p>
              <p v-for="item in report.result.skipped" :key="item.reason">
                {{ t(skipReasonKey(item.reason), { count: item.count }, item.count) }}
              </p>
            </template>
          </UiAlertDescription>
        </UiAlert>
      </div>
      <div v-if="selectable" class="flex flex-wrap items-center gap-x-4 gap-y-2">
        <label class="flex min-h-6 items-center gap-2 text-sm max-md:min-h-11">
          <UiCheckbox
            data-select-all
            :model-value="allSelected"
            @update:model-value="selectAll($event === true)"
          />
          {{ t('projects.selection.all', { count: rows.length }, rows.length) }}
        </label>
        <template v-if="selection.length > 0">
          <p class="text-sm font-medium">
            {{ t('projects.selection.count', { count: selection.length }, selection.length) }}
          </p>
          <UiButton size="sm" class="max-md:h-11" @click="startSelection('add')">
            {{ t('projects.selection.add.title') }}
          </UiButton>
          <UiButton
            v-if="selection.some((row) => row.project_ids.length > 0)"
            variant="outline"
            size="sm"
            class="max-md:h-11"
            @click="startSelection('remove')"
          >
            {{ t('projects.selection.remove.title') }}
          </UiButton>
        </template>
      </div>
      <TransactionRows
        v-model:selected="selected"
        :selectable="selectable"
        :items="rows"
        :label="t('transactions.booked')"
        :more="transactions.hasNextPage.value"
        :busy="transactions.asyncStatus.value === 'loading'"
        show-account
        @more="transactions.loadNextPage()"
        @categorize="correcting = rows.find((row) => row.id === $event) ?? null"
        @project="grouping = rows.find((row) => row.id === $event) ?? null"
      />
    </section>

    <template #dialogs>
      <CategoryFlow v-model:transaction="correcting" />
      <ProjectFlow v-model:transaction="grouping" />
      <ProjectSelectionDialog
        v-model:open="selectionOpen"
        :action="action"
        :transactions="selection"
        @done="finished"
        @close-auto-focus="focusAfterSelection"
      />
    </template>
  </ViewFrame>
</template>
