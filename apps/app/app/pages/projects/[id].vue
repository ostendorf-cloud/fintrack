<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'
import { barLengths } from '~/utils/statistics'

const { t } = useI18n()
const route = useRoute()
const notify = useNotify()
const localePath = useLocalePath()
const session = useSessionStore()
const { money } = useFormat()
const id = computed(() => String(route.params.id))
const query = useProjectQuery(id)
const transactions = useProjectTransactionsQuery(id)
const { closeProject, reopenProject, deleteProject, removeProjectTransaction } = useMutations()

const project = computed(() => query.data.value?.project)
const currencies = computed(() => query.data.value?.currencies ?? [])
const household = computed(() => !!session.household && project.value?.space_id === session.household.id)
const { name } = useStatisticsCategoryName(() => (household.value ? 'household' : 'person'))
const open = computed(() => project.value?.closed_at === null)
const title = computed(() => project.value?.name ?? t('projects.title'))
useHead({ title })

const status = computed<ViewStatus>(() => {
  if (project.value) return 'content'
  if (query.status.value === 'pending') return 'loading'
  return isNotFound(query.error.value) ? 'empty' : 'error'
})

function lengths(categories: Schemas['ProjectCategory'][]) {
  return barLengths(categories.map((item) => item.spent))
}

// A row shows what counts, or says that it does not. It has no buttons of its category.
const rows = computed(
  () =>
    transactions.data.value?.pages.flatMap((page) =>
      page.items.map(({ transaction, counted_amount }) => ({
        ...transaction,
        category_id: undefined,
        suggestion: null,
        project_ids: undefined,
        counted_amount,
      })),
    ) ?? [],
)

// The transactions page with the period and the space of the project already set.
const toTransactions = computed(() => {
  const value = project.value
  const query = filterQuery({
    ...noFilters,
    from: value?.starts_on ?? '',
    to: value?.ends_on ?? '',
    space_id: household.value ? (value?.space_id ?? '') : '',
  })
  return localePath({ path: '/transactions', query: { ...query } })
})

async function run(action: () => Promise<unknown>, done: string) {
  try {
    await action()
    notify.success(t(done))
    return true
  } catch (error) {
    notify.failure(error)
    return false
  }
}
// A button that was used is gone afterwards, so the focus moves on: Close and Reopen replace each
// other, and a row that was taken out gives it to the next one.
async function toggle(action: () => Promise<unknown>, done: string) {
  if (!(await run(action, done))) return
  await nextTick()
  document.querySelector<HTMLElement>('#main [data-closing]')?.focus()
}
const close = () => toggle(() => closeProject.mutateAsync(id.value), 'projects.closing.done')
const reopen = () => toggle(() => reopenProject.mutateAsync(id.value), 'projects.reopening.done')

const list = useTemplateRef<{ focusRow: (id: string) => void }>('list')
const heading = useTemplateRef('heading')
async function takeOut(transactionId: string) {
  const index = rows.value.findIndex((row) => row.id === transactionId)
  const action = () => removeProjectTransaction.mutateAsync({ id: id.value, transactionId })
  if (!(await run(action, 'projects.taken'))) return
  await nextTick()
  const next = rows.value[index] ?? rows.value[index - 1]
  if (next) list.value?.focusRow(next.id)
  else heading.value?.focus()
}

const changeOpen = ref(false)
const deleteOpen = ref(false)
async function remove() {
  try {
    await deleteProject.mutateAsync(id.value)
    notify.success(t('projects.delete.done'))
    await navigateTo(localePath('/projects'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="title"
    :status="status"
    :error="query.error.value"
    :empty-title="t('projects.notFound.title')"
    :empty-text="t('projects.notFound.text')"
    @retry="query.refetch()"
  >
    <template #back>
      <p>
        <NuxtLink
          :to="localePath('/projects')"
          class="inline-flex min-h-6 items-center gap-1.5 text-sm underline-offset-4 hover:underline max-md:min-h-11"
        >
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('projects.back') }}
        </NuxtLink>
      </p>
    </template>
    <template #actions>
      <template v-if="project">
        <UiButton v-if="open" class="max-md:h-11" @click="changeOpen = true">
          {{ t('projects.change') }}
        </UiButton>
        <UiButton v-if="open" data-closing variant="outline" class="max-md:h-11" @click="close">
          {{ t('projects.closing.action') }}
        </UiButton>
        <UiButton v-else data-closing class="max-md:h-11" @click="reopen">
          {{ t('projects.reopening.action') }}
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" @click="deleteOpen = true">
          {{ t('projects.delete.action') }}
        </UiButton>
      </template>
    </template>

    <div v-if="project" class="flex flex-col gap-6">
      <div class="flex flex-col gap-2">
        <p v-if="!open">
          <UiBadge variant="secondary">{{ t('projects.closed') }}</UiBadge>
        </p>
        <ProjectFigures :project="project" />
      </div>

      <section v-for="currency in currencies" :key="currency.currency" class="flex flex-col gap-3">
        <h2 class="font-semibold">{{ t('projects.byCategory', { currency: currency.currency }) }}</h2>
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="(category, index) in currency.categories"
            :key="category.category_ids.join() || 'unsorted'"
            class="flex flex-col gap-1.5 p-4"
          >
            <div class="flex items-baseline justify-between gap-4">
              <span class="min-w-0 break-words">{{ name(category.category_ids) }}</span>
              <span class="font-semibold tabular-nums">{{ money(category.spent, currency.currency) }}</span>
            </div>
            <StatisticsBar :length="lengths(currency.categories)[index]!" />
            <ul v-if="category.subcategories.length > 0" class="flex flex-col gap-1 pl-4 text-sm">
              <li
                v-for="sub in category.subcategories"
                :key="sub.category_ids.join()"
                class="flex justify-between gap-4"
              >
                <span class="min-w-0 break-words">{{ name(sub.category_ids) }}</span>
                <span class="tabular-nums">{{ money(sub.spent, currency.currency) }}</span>
              </li>
            </ul>
          </li>
        </ul>
      </section>

      <section aria-labelledby="project-transactions" class="flex flex-col gap-3">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <h2
            id="project-transactions"
            ref="heading"
            tabindex="-1"
            class="rounded-sm font-semibold outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {{ t('transactions.title') }}
          </h2>
          <NuxtLink
            v-if="open"
            :to="toTransactions"
            class="inline-flex min-h-6 items-center text-sm underline underline-offset-4 max-md:min-h-11"
          >
            {{ t('projects.choose') }}
          </NuxtLink>
        </div>
        <UiAlert v-if="transactions.error.value" variant="destructive" role="alert">
          <UiAlertDescription>
            <p>{{ t('transactions.failed') }}</p>
            <UiButton variant="outline" size="sm" class="mt-3" @click="transactions.refetch()">
              {{ t('states.error.retry') }}
            </UiButton>
          </UiAlertDescription>
        </UiAlert>
        <div v-if="transactions.status.value === 'pending'" role="status">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton class="h-16" />
        </div>
        <TransactionRows
          v-else-if="rows.length > 0"
          ref="list"
          :items="rows"
          :label="t('transactions.booked')"
          :more="transactions.hasNextPage.value"
          :busy="transactions.asyncStatus.value === 'loading'"
          :take-out="open"
          show-account
          @more="transactions.loadNextPage()"
          @take-out="takeOut"
        />
        <p v-else-if="!transactions.error.value" class="text-sm text-muted-foreground">
          {{ t('projects.noTransactions') }}
        </p>
      </section>
    </div>

    <template #dialogs>
      <template v-if="project">
        <ProjectDialog v-model:open="changeOpen" :space-id="project.space_id" :project="project" />
        <ConfirmDialog
          v-model:open="deleteOpen"
          :title="t('projects.delete.title', { name: project.name })"
          :description="t('projects.delete.text')"
          :confirm-label="t('projects.delete.confirm')"
          @confirm="remove"
        />
      </template>
    </template>
  </ViewFrame>
</template>
