<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Contract, ContractRejection, ContractSuggestion } from '@fintrack/api-client'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const notify = useNotify()
const session = useSessionStore()
const { money, day } = useFormat()
const { deleteContract, rejectSuggestion, restoreSuggestion } = useMutations()
useHead({ title: () => t('contracts.title') })

// The view is in the address. Without a household there is only the own one.
const view = computed({
  get: () => (session.household && route.query.view === 'household' ? 'household' : 'person'),
  set: (value: string) => void router.replace({ query: value === 'household' ? { view: 'household' } : {} }),
})
const views = computed(() => [
  { value: 'person', label: t('contracts.view.person') },
  { value: 'household', label: session.household?.name ?? '' },
])

const contracts = useContractsQuery()
const suggestions = useContractSuggestionsQuery()
const rejections = useContractRejectionsQuery()
const summary = useContractSummaryQuery(view)
const accountsQuery = useAccountsQuery()
const accounts = computed(() => accountsQuery.data.value?.items ?? [])
const accountName = (id: string) => accounts.value.find((account) => account.id === id)?.name ?? ''

function inView<T extends { space_id: string }>(items: T[] | undefined): T[] {
  return (items ?? []).filter((item) => view.value === 'person' || item.space_id === session.household?.id)
}
const all = computed(() => inView(contracts.data.value?.items))
const byDue = (a: Contract, b: Contract) =>
  a.next_due_on.localeCompare(b.next_due_on) || a.name.localeCompare(b.name)
const running = computed(() => all.value.filter((item) => !item.ended).sort(byDue))
const ended = computed(() => all.value.filter((item) => item.ended))
const offered = computed(() => inView(suggestions.data.value?.items))
const rejected = computed(() => inView(rejections.data.value?.items))
const totals = computed(() => summary.data.value?.totals ?? [])
const expected = computed(() => summary.data.value?.expected ?? [])

const queries = [contracts, suggestions, rejections, summary]
const status = computed(() => {
  if (queries.some((query) => query.status.value === 'pending')) return 'loading'
  const failed = queries.some((query) => query.status.value === 'error')
  return pickViewStatus(
    failed ? 'error' : 'success',
    all.value.length + offered.value.length + rejected.value.length,
  )
})
const error = computed(() => queries.map((query) => query.error.value).find(Boolean))
function retry() {
  for (const query of queries) void query.refetch()
}

const editOpen = ref(false)
const editing = ref<Contract | null>(null)
const confirming = ref<ContractSuggestion | null>(null)
function edit(contract: Contract | null, suggestion: ContractSuggestion | null = null) {
  editing.value = contract
  confirming.value = suggestion
  editOpen.value = true
}

const rejectOpen = ref(false)
const rejecting = ref<ContractSuggestion | null>(null)
function askReject(suggestion: ContractSuggestion) {
  rejecting.value = suggestion
  rejectOpen.value = true
}
async function reject() {
  if (!rejecting.value) return
  try {
    await rejectSuggestion.mutateAsync(rejecting.value.id)
    notify.success(t('contracts.suggestions.rejected'))
  } catch (failure) {
    notify.failure(failure)
  }
}

const deleteOpen = ref(false)
const deleting = ref<Contract | null>(null)
function askDelete(contract: Contract) {
  deleting.value = contract
  deleteOpen.value = true
}
async function remove() {
  if (!deleting.value) return
  try {
    await deleteContract.mutateAsync(deleting.value.id)
    notify.success(t('contracts.delete.done'))
  } catch (failure) {
    notify.failure(failure)
  }
}

async function restore(rejection: ContractRejection) {
  try {
    await restoreSuggestion.mutateAsync(rejection.id)
    notify.success(t('contracts.rejected.restored'))
  } catch (failure) {
    notify.failure(failure)
  }
}

const partyName = (item: { counterparty_name: string; counterparty_iban: string }) =>
  item.counterparty_name || item.counterparty_iban
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('contracts.title')"
    :description="t('contracts.description')"
    :status="status"
    :error="error"
    :empty-title="t('contracts.empty.title')"
    :empty-text="t('contracts.empty.text')"
    @retry="retry"
  >
    <template #actions>
      <UiButton v-if="status === 'content'" class="max-md:h-11" @click="edit(null)">
        {{ t('contracts.add') }}
      </UiButton>
    </template>
    <template v-if="session.household" #filters>
      <SelectField v-model="view" class="max-w-xs" :label="t('contracts.view.label')" :options="views" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="edit(null)">{{ t('contracts.add') }}</UiButton>
    </template>

    <section v-if="totals.length > 0" :aria-label="t('contracts.sums.title')" class="flex flex-col gap-3">
      <h2 class="font-semibold">{{ t('contracts.sums.title') }}</h2>
      <div v-for="total in totals" :key="total.currency" class="rounded-lg border bg-card p-4">
        <dl class="grid gap-3 sm:grid-cols-2">
          <div>
            <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.fixedPerMonth') }}</dt>
            <dd class="text-lg font-semibold tabular-nums">
              {{ money(total.fixed_per_month, total.currency) }}
            </dd>
          </div>
          <div>
            <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.fixedPerYear') }}</dt>
            <dd class="text-lg font-semibold tabular-nums">
              {{ money(total.fixed_per_year, total.currency) }}
            </dd>
          </div>
          <template v-if="/[1-9]/.test(total.saving_per_year)">
            <div>
              <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.savingPerMonth') }}</dt>
              <dd class="tabular-nums">{{ money(total.saving_per_month, total.currency) }}</dd>
            </div>
            <div>
              <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.savingPerYear') }}</dt>
              <dd class="tabular-nums">{{ money(total.saving_per_year, total.currency) }}</dd>
            </div>
          </template>
          <div>
            <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.expected') }}</dt>
            <dd class="tabular-nums">{{ money(total.expected, total.currency) }}</dd>
          </div>
        </dl>
      </div>
    </section>

    <section
      v-if="expected.length > 0"
      :aria-label="t('contracts.expected.title')"
      class="flex flex-col gap-3"
    >
      <h2 class="font-semibold">{{ t('contracts.expected.title') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="item in expected"
          :key="`${item.contract_id} ${item.due_on}`"
          class="flex flex-wrap items-center justify-between gap-3 p-4"
        >
          <div class="min-w-0">
            <p class="font-medium break-words">{{ item.name }}</p>
            <p class="text-sm text-muted-foreground">{{ day(item.due_on) }}</p>
          </div>
          <div class="flex items-center gap-2">
            <UiBadge v-if="item.saving" variant="secondary">{{ t('contracts.saving') }}</UiBadge>
            <span class="tabular-nums">{{ money(item.amount, item.currency) }}</span>
          </div>
        </li>
      </ul>
    </section>

    <section
      v-if="offered.length > 0"
      :aria-label="t('contracts.suggestions.title')"
      class="flex flex-col gap-3"
    >
      <h2 class="font-semibold">{{ t('contracts.suggestions.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('contracts.suggestions.text') }}</p>
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="item in offered"
          :key="item.id"
          class="flex flex-wrap items-start justify-between gap-3 p-4"
        >
          <div class="flex min-w-0 flex-col gap-1">
            <h3 class="font-medium break-words">{{ item.name }}</h3>
            <p class="text-sm tabular-nums">
              {{ money(item.amount, item.currency) }} · {{ t(`contracts.interval.${item.interval}`) }}
            </p>
            <p class="text-sm text-muted-foreground">
              {{ t('contracts.lastCharge', { date: day(item.last_charge_on) }) }} ·
              {{ accountName(item.account_id) }}
            </p>
            <div v-if="item.unconfirmed || item.saving" class="flex flex-wrap gap-2">
              <UiBadge v-if="item.unconfirmed" variant="outline">
                {{ t('contracts.suggestions.unconfirmed') }}
              </UiBadge>
              <UiBadge v-if="item.saving" variant="secondary">{{ t('contracts.saving') }}</UiBadge>
            </div>
          </div>
          <div class="flex gap-2">
            <UiButton size="sm" class="max-md:h-11" @click="edit(null, item)">
              {{ t('contracts.suggestions.confirm') }}
              <span class="sr-only">{{ item.name }}</span>
            </UiButton>
            <UiButton variant="outline" size="sm" class="max-md:h-11" @click="askReject(item)">
              {{ t('contracts.suggestions.reject') }}
              <span class="sr-only">{{ item.name }}</span>
            </UiButton>
          </div>
        </li>
      </ul>
    </section>

    <template
      v-for="group in [
        { key: 'list', title: t('contracts.list.title'), items: running },
        { key: 'ended', title: t('contracts.ended.title'), items: ended },
      ]"
      :key="group.key"
    >
      <section v-if="group.items.length > 0" :aria-label="group.title" class="flex flex-col gap-3">
        <h2 class="font-semibold">{{ group.title }}</h2>
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="item in group.items"
            :key="item.id"
            class="flex flex-wrap items-start justify-between gap-3 p-4"
          >
            <div class="flex min-w-0 flex-col gap-1">
              <h3 class="font-medium break-words">{{ item.name }}</h3>
              <p class="text-sm tabular-nums">
                {{ money(item.amount, item.currency) }} · {{ t(`contracts.interval.${item.interval}`) }}
              </p>
              <p
                v-if="view === 'person' && item.space_id === session.household?.id"
                class="text-sm tabular-nums"
              >
                {{ t('contracts.ownPart', { amount: money(item.my_amount, item.currency) }) }}
              </p>
              <p class="text-sm text-muted-foreground">
                <template v-if="!item.ended">
                  {{ t('contracts.nextDue', { date: day(item.next_due_on) }) }} ·
                </template>
                {{
                  item.last_charge_on
                    ? t('contracts.lastCharge', { date: day(item.last_charge_on) })
                    : t('contracts.noCharge')
                }}
                · {{ accountName(item.account_id) }}
              </p>
              <p v-if="item.ends_on" class="text-sm text-muted-foreground">
                {{
                  item.renewal_months === null
                    ? t('contracts.endsOn', { date: day(item.ends_on) })
                    : t('contracts.renews', item.renewal_months)
                }}
              </p>
              <p v-if="item.cancel_by && !item.ended" class="text-sm font-medium">
                {{ t('contracts.cancelBy', { date: day(item.cancel_by) }) }}
              </p>
              <p v-if="item.price_note" class="text-sm break-words whitespace-pre-line">
                {{ item.price_note }}
              </p>
              <div v-if="item.saving" class="flex">
                <UiBadge variant="secondary">{{ t('contracts.saving') }}</UiBadge>
              </div>
            </div>
            <div class="flex gap-2">
              <UiButton variant="outline" size="sm" class="max-md:h-11" @click="edit(item)">
                {{ t('contracts.edit') }}
                <span class="sr-only">{{ item.name }}</span>
              </UiButton>
              <UiButton variant="outline" size="sm" class="max-md:h-11" @click="askDelete(item)">
                {{ t('contracts.delete.action') }}
                <span class="sr-only">{{ item.name }}</span>
              </UiButton>
            </div>
          </li>
        </ul>
      </section>
    </template>

    <section
      v-if="rejected.length > 0"
      :aria-label="t('contracts.rejected.title')"
      class="flex flex-col gap-3"
    >
      <h2 class="font-semibold">{{ t('contracts.rejected.title') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="item in rejected"
          :key="item.id"
          class="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
        >
          <div class="min-w-0 text-sm">
            <p class="break-words">{{ partyName(item) }}</p>
            <p class="text-muted-foreground tabular-nums">
              {{ money(item.amount, item.currency) }} · {{ t(`contracts.interval.${item.interval}`) }} ·
              {{ accountName(item.account_id) }}
            </p>
          </div>
          <UiButton variant="ghost" size="sm" class="max-md:h-11" @click="restore(item)">
            {{ t('contracts.rejected.restore') }}
            <span class="sr-only">{{ partyName(item) }}</span>
          </UiButton>
        </li>
      </ul>
    </section>

    <template #dialogs>
      <ContractDialog
        v-model:open="editOpen"
        :accounts="accounts"
        :contract="editing"
        :suggestion="confirming"
      />
      <ConfirmDialog
        v-model:open="rejectOpen"
        :title="t('contracts.suggestions.rejectTitle', { name: rejecting?.name ?? '' })"
        :description="t('contracts.suggestions.rejectText')"
        :confirm-label="t('contracts.suggestions.reject')"
        @confirm="reject"
      />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('contracts.delete.title', { name: deleting?.name ?? '' })"
        :description="t('contracts.delete.text')"
        :confirm-label="t('contracts.delete.action')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>
