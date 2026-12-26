<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import type { Transaction } from '@cashflut/api-client'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const session = useSessionStore()
const notify = useNotify()
const { money, signedMoney, day, dateTime } = useFormat()
const { renameAccount, deleteAccount, removeTransaction } = useMutations()

const id = computed(() => String(route.params.id))
const query = useAccountQuery(id)
const account = computed(() => query.data.value)
const manager = computed(() => account.value?.managed_by.user_id === session.me?.id)
const notFound = computed(() => !account.value && isNotFound(query.error.value))
const status = computed<ViewStatus>(() => {
  if (notFound.value) return 'empty'
  return pickViewStatus(query.status.value, account.value ? 1 : 0)
})
const title = computed(() => account.value?.name ?? t('account.title'))
useHead({ title })

const filters = computed(() => ({ ...noFilters, account_id: id.value }))
const transactions = useTransactionsQuery(filters)
const rows = computed(() => transactions.data.value?.pages.flatMap((page) => page.items) ?? [])
const rowStatus = computed(() => pickViewStatus(transactions.status.value, rows.value.length))

const pending = usePendingQuery(filters)
const pendingRows = computed(() => pending.data.value?.items ?? [])
const correcting = ref<Transaction | null>(null)
const grouping = ref<Transaction | null>(null)

const renameOpen = ref(false)
const name = ref('')
const nameError = ref<string>()
const renameFailure = ref<unknown>(null)
const deleteOpen = ref(false)

const balanceOpen = ref(false)
const entryOpen = ref(false)
const entry = ref<Transaction | null>(null)
const removeOpen = ref(false)
const removeTarget = ref<Transaction | null>(null)

function startEntry(item: Transaction | null) {
  entry.value = item
  entryOpen.value = true
}

function askRemove(item: Transaction) {
  removeTarget.value = item
  removeOpen.value = true
}

async function removeEntry() {
  if (!removeTarget.value) return
  try {
    await removeTransaction.mutateAsync(removeTarget.value.id)
    notify.success(t('transactions.removed'))
  } catch (error) {
    notify.failure(error)
  }
}

function startRename() {
  name.value = account.value?.name ?? ''
  nameError.value = undefined
  renameFailure.value = null
  renameOpen.value = true
}

async function rename() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  renameFailure.value = null
  try {
    await renameAccount.mutateAsync({ id: id.value, name: value })
    renameOpen.value = false
    notify.success(t('account.rename.saved'))
  } catch (error) {
    renameFailure.value = error
  }
}

async function remove() {
  try {
    await deleteAccount.mutateAsync(id.value)
    notify.success(t('account.delete.done'))
    await navigateTo(localePath('/'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    :title="title"
    :status="status"
    :error="query.error.value"
    :empty-title="t('account.notFound.title')"
    :empty-text="t('account.notFound.text')"
    @retry="query.refetch()"
  >
    <template #back>
      <p>
        <NuxtLink
          :to="localePath('/')"
          class="inline-flex min-h-6 items-center gap-1.5 text-sm underline-offset-4 hover:underline max-md:min-h-11"
        >
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('account.back') }}
        </NuxtLink>
      </p>
    </template>
    <template #actions>
      <template v-if="account && manager">
        <UiButton v-if="!account.connected" class="max-md:h-11" @click="startEntry(null)">
          {{ t('transactions.add') }}
        </UiButton>
        <UiButton v-if="!account.connected" variant="outline" class="max-md:h-11" @click="balanceOpen = true">
          {{ t('account.setBalance.action') }}
        </UiButton>
        <UiButton as-child variant="outline" class="max-md:h-11">
          <NuxtLink :to="localePath(`/import/${account.id}`)">{{ t('account.import') }}</NuxtLink>
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" @click="startRename">
          {{ t('account.rename.action') }}
        </UiButton>
      </template>
    </template>

    <div v-if="account" class="flex flex-col gap-6">
      <div class="grid items-start gap-4 lg:grid-cols-2">
        <UiCard>
          <UiCardHeader>
            <h2 class="leading-none font-semibold">{{ t('account.balance.title') }}</h2>
          </UiCardHeader>
          <UiCardContent class="flex flex-col gap-4">
            <div v-if="account.balance">
              <p class="text-2xl font-semibold tabular-nums">
                {{ money(account.balance.amount, account.currency) }}
              </p>
              <p class="text-sm text-muted-foreground">
                {{ t('accounts.asOf', { date: day(account.balance.as_of) }) }}
              </p>
            </div>
            <p v-else class="text-muted-foreground">{{ t('accounts.noBalance') }}</p>
            <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[9rem_1fr]">
              <dt class="text-muted-foreground">{{ t('account.details.kind') }}</dt>
              <dd>{{ t(`accountKind.${account.kind}`) }}</dd>
              <template v-if="account.iban">
                <dt class="text-muted-foreground">{{ t('account.details.iban') }}</dt>
                <dd class="break-all">{{ account.iban }}</dd>
              </template>
              <dt class="text-muted-foreground">{{ t('account.details.manager') }}</dt>
              <dd class="break-words">{{ account.managed_by.name || account.managed_by.email }}</dd>
              <template v-if="account.connection_state">
                <dt class="text-muted-foreground">{{ t('account.details.connection') }}</dt>
                <dd>{{ t(`connectionState.${account.connection_state}`) }}</dd>
              </template>
              <template v-if="account.synced_at">
                <dt class="text-muted-foreground">{{ t('account.details.synced') }}</dt>
                <dd>{{ dateTime(account.synced_at) }}</dd>
              </template>
            </dl>
          </UiCardContent>
        </UiCard>
        <AccountHousehold :account="account" />
      </div>

      <PendingRows :items="pendingRows" :failed="!!pending.error.value" @retry="pending.refetch()" />

      <section aria-labelledby="account-transactions" class="flex flex-col gap-3">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="account-transactions" class="font-semibold">{{ t('transactions.title') }}</h2>
          <NuxtLink
            :to="localePath({ path: '/transactions', query: { account_id: account.id } })"
            class="inline-block py-1 text-sm underline underline-offset-4"
          >
            {{ t('account.filter') }}
          </NuxtLink>
        </div>
        <div v-if="rowStatus === 'loading'" role="status" class="flex flex-col gap-3">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton v-for="n in 3" :key="n" class="h-16" />
        </div>
        <UiAlert v-if="transactions.error.value" variant="destructive" role="alert">
          <UiAlertDescription>
            <p>{{ t('transactions.failed') }}</p>
            <UiButton variant="outline" size="sm" class="mt-3" @click="transactions.refetch()">
              {{ t('states.error.retry') }}
            </UiButton>
          </UiAlertDescription>
        </UiAlert>
        <p v-if="rowStatus === 'empty' && pendingRows.length === 0" class="text-sm text-muted-foreground">
          {{ t('account.noTransactions') }}
        </p>
        <TransactionRows
          v-if="rowStatus === 'content'"
          :items="rows"
          :label="t('transactions.booked')"
          :more="transactions.hasNextPage.value"
          :busy="transactions.asyncStatus.value === 'loading'"
          :editable="manager"
          @more="transactions.loadNextPage()"
          @edit="startEntry"
          @remove="askRemove"
          @categorize="correcting = rows.find((row) => row.id === $event) ?? null"
          @project="grouping = rows.find((row) => row.id === $event) ?? null"
        />
      </section>

      <ImportList v-if="manager" :account-id="account.id" />

      <section v-if="manager" aria-labelledby="account-delete" class="flex max-w-2xl flex-col gap-2">
        <h2 id="account-delete" class="font-semibold">{{ t('account.delete.title') }}</h2>
        <template v-if="account.connected">
          <p class="text-sm text-muted-foreground">{{ t('account.delete.connected') }}</p>
          <p>
            <NuxtLink
              :to="localePath('/bank-access')"
              class="inline-block py-1 text-sm underline underline-offset-4"
            >
              {{ t('account.delete.toBankAccess') }}
            </NuxtLink>
          </p>
        </template>
        <template v-else>
          <p class="text-sm text-muted-foreground">{{ t('account.delete.text') }}</p>
          <div>
            <UiButton variant="destructive" class="max-md:h-11" @click="deleteOpen = true">
              {{ t('account.delete.action') }}
            </UiButton>
          </div>
        </template>
      </section>
    </div>

    <template #dialogs>
      <template v-if="account && manager">
        <BalanceDialog v-model:open="balanceOpen" :account="account" />
        <TransactionDialog v-model:open="entryOpen" :account-id="account.id" :transaction="entry" />
        <ConfirmDialog
          v-model:open="removeOpen"
          :title="
            t('transactions.confirmTitle', { date: removeTarget ? day(removeTarget.booking_date) : '' })
          "
          :description="
            t('transactions.confirmText', {
              amount: removeTarget ? signedMoney(removeTarget.amount, removeTarget.currency) : '',
              name: removeTarget?.counterparty_name || removeTarget?.purpose || '',
            })
          "
          :confirm-label="t('transactions.remove')"
          @confirm="removeEntry"
        />
      </template>
      <CategoryFlow v-model:transaction="correcting" />
      <ProjectFlow v-model:transaction="grouping" />
      <FormDialog
        v-model:open="renameOpen"
        :title="t('account.rename.action')"
        :description="t('account.rename.description')"
        :submit-label="t('form.save')"
        :busy="renameAccount.isLoading.value"
        :failure="renameFailure"
        @submit="rename"
      >
        <TextField
          v-model="name"
          :label="t('account.rename.field')"
          :error="nameError"
          :maxlength="100"
          required
        />
      </FormDialog>
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('account.delete.confirmTitle', { name: title })"
        :description="t('account.delete.confirmText')"
        :confirm-label="t('account.delete.action')"
        @confirm="remove"
      />
    </template>

    <template #empty-action>
      <UiButton as-child variant="outline">
        <NuxtLink :to="localePath('/')">{{ t('account.back') }}</NuxtLink>
      </UiButton>
    </template>
  </ViewFrame>
</template>
