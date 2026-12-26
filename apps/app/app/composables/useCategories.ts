// SPDX-License-Identifier: Elastic-2.0

import type { Category } from '@cashflut/api-client'

/** The categories of the spaces of the person, with their names in the active language. */
export function useCategories() {
  const { t } = useI18n()
  const session = useSessionStore()
  const query = useCategoriesQuery()
  const items = computed(() => query.data.value?.items ?? [])

  const label = (category: Category | undefined) => categoryLabel(t, category, session.household?.id)

  /** The name with the main category in front of it. */
  function path(category: Category): string {
    const parent = items.value.find((item) => item.id === category.parent_id)
    return parent ? `${label(parent)} › ${label(category)}` : label(category)
  }

  /** The name of the category with this id, Unsorted for none. It says when the list is missing. */
  function name(id: string | null): string {
    if (id === null) return t('category.unsorted')
    const found = items.value.find((item) => item.id === id)
    if (found) return path(found)
    // The list did not load, is not there yet, or is older than the transaction.
    return query.status.value === 'error' ? t('category.unavailable') : t('states.loading')
  }

  const inSpace = (spaceId: string) => items.value.filter((item) => item.space_id === spaceId)
  const options = (spaceId: string) => categoryOptions(inSpace(spaceId), label)

  return { query, items, label, path, name, inSpace, options }
}
