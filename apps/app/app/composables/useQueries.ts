// SPDX-License-Identifier: Elastic-2.0

import { useInfiniteQuery, useQuery } from '@pinia/colada'
import type { MaybeRefOrGetter } from 'vue'
import type { FigureFilter, StatisticsView } from '../utils/statistics'

// Every server read of the app. The first part of each key is a root that the mutations and the
// live events invalidate.

/** The body of a successful answer. The client throws for every failure. */
export function body<T>(result: { data?: T }): T {
  if (result.data === undefined) throw new Error('The API answered without a body')
  return result.data
}

const limit = 200

export function useAccountsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'list'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/accounts', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useAccountQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/accounts/{id}', { params: { path: { id: toValue(id) } }, signal })),
  })
}

/** The imports of an account. Only its manager may read them. */
export function useImportsQuery(id: MaybeRefOrGetter<string>, enabled: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['imports', toValue(id)],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/accounts/{id}/imports', {
            params: { path: { id: toValue(id) }, query: { limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

/** The transactions, newest first, one page at a time. */
export function useTransactionsQuery(filters: MaybeRefOrGetter<TransactionFilters>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['transactions', filterQuery(toValue(filters))],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/transactions', {
          params: {
            query: { ...apiFilters(toValue(filters)), limit: 50, cursor: pageParam || undefined },
          },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}

/** The pending transactions, all at once: there are few of them. */
export function usePendingQuery(filters: MaybeRefOrGetter<TransactionFilters>) {
  const { $api } = useNuxtApp()
  // Pending entries have no category, so the list knows no filter by category.
  const query = () => filterQuery({ ...toValue(filters), category_id: '', unsorted: '' })
  return useQuery({
    key: () => ['pending', query()],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/pending-transactions', {
            params: { query: { ...query(), limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

/** The categories of every space of the person. */
export function useCategoriesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['categories'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/categories', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The budgets of every space of the person with what is spent of them. */
export function useBudgetsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['budgets'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/budgets', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The savings goals of every space of the person with what is saved of them. */
export function useGoalsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['goals'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/goals', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useForecastQuery(view: MaybeRefOrGetter<StatisticsView>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['forecast', toValue(view)],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/forecast', { params: { query: { view: toValue(view) } }, signal })),
  })
}

/** The rules of every space of the person, in the order they apply. */
export function useRulesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['rules'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/category-rules', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useHouseholdQuery() {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  const id = computed(() => session.household?.id ?? '')
  return useQuery({
    key: () => ['household', id.value],
    enabled: () => id.value !== '',
    query: async ({ signal }) =>
      body(await $api.GET('/v1/households/{id}', { params: { path: { id: id.value } }, signal })),
  })
}

export function useInvitationsQuery() {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  const id = computed(() => session.household?.id ?? '')
  return useQuery({
    key: () => ['invitations', id.value],
    enabled: () => id.value !== '',
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/households/{id}/invitations', {
            params: { path: { id: id.value }, query: { limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

export function useReceivedInvitationsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['received'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/invitations', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The bank applications and the redirect address to register for one. */
export function useApplicationsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['applications'],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/bank-applications', { params: { query: { limit } }, signal })),
  })
}

export function useConnectionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['connections'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/bank-connections', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useBanksQuery(country: MaybeRefOrGetter<string>, enabled: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['banks', toValue(country)],
    enabled: () => toValue(enabled),
    // The list of a country changes rarely, and the provider limits the requests.
    staleTime: 10 * 60_000,
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/banks', {
            params: { query: { country: toValue(country), limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

/** The figures of a month, per currency. */
export function useStatisticsQuery(
  choice: MaybeRefOrGetter<{ view: StatisticsView; month: string }>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['statistics', 'figures', toValue(choice).view, toValue(choice).month],
    enabled: () => toValue(enabled),
    query: async ({ signal }) => {
      const { view, month } = toValue(choice)
      return body(await $api.GET('/v1/statistics', { params: { query: { view, month } }, signal }))
    },
  })
}

/** What is owned and owed, per currency. The key starts like those of the statistics: what changes one changes the other. */
export function useNetWorthQuery(choice: MaybeRefOrGetter<{ view: StatisticsView; month: string }>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['statistics', 'net-worth', toValue(choice).view, toValue(choice).month],
    query: async ({ signal }) => {
      const { view, month } = toValue(choice)
      return body(await $api.GET('/v1/net-worth', { params: { query: { view, month } }, signal }))
    },
  })
}

/** The transactions behind a figure, newest first, one page at a time. */
export function useStatisticsTransactionsQuery(
  choice: MaybeRefOrGetter<{ view: StatisticsView; currency: string; filter: FigureFilter }>,
) {
  const { $api } = useNuxtApp()
  const query = () => {
    const { view, currency, filter } = toValue(choice)
    return {
      view,
      currency,
      figure: filter.figure,
      from: filter.from,
      to: filter.to,
      category_id: filter.category_id.length > 0 ? filter.category_id : undefined,
      unsorted: filter.unsorted || undefined,
      counterparty: filter.counterparty || undefined,
      space_id: filter.space_id || undefined,
    }
  }
  return useInfiniteQuery({
    key: () => ['statistics', 'transactions', JSON.stringify(query())],
    enabled: () => toValue(choice).currency !== '',
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/statistics/transactions', {
          params: { query: { ...query(), limit: 50, cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}

// Every read about contracts is under the root `contracts`.

/** The contracts of every space of the person, ended ones included. */
export function useContractsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'list'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/contracts', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useContractSuggestionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'suggestions'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/contract-suggestions', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useContractRejectionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'rejections'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/contract-rejections', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useContractSummaryQuery(scope: MaybeRefOrGetter<'person' | 'household'>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'summary', toValue(scope)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/contract-summary', {
          params: { query: { scope: toValue(scope) } },
          signal,
        }),
      ),
  })
}

/** Whether a model suggests categories, for which spaces, and what it used today. */
export function useAiQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['ai'],
    query: async ({ signal }) => body(await $api.GET('/v1/ai', { signal })),
  })
}

/** The conversations of the person, newest first. */
export function useConversationsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['conversations', 'list'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/conversations', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useConversationQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['conversations', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/conversations/{id}', { params: { path: { id: toValue(id) } }, signal })),
  })
}

// Every read about projects is under the root `projects`.

/** The projects of every space of the person with what they cost. */
export function useProjectsQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['projects', 'list'],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/projects', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useProjectQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['projects', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/projects/{id}', { params: { path: { id: toValue(id) } }, signal })),
  })
}

/** The transactions of a project, newest first, one page at a time. */
export function useProjectTransactionsQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['projects', 'transactions', toValue(id)],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/projects/{id}/transactions', {
          params: { path: { id: toValue(id) }, query: { limit: 50, cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}
