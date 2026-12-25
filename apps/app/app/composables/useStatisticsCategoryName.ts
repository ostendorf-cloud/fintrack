// SPDX-License-Identifier: Elastic-2.0

/**
 * The name of an entry of the statistics by its categories: the one of the personal space names it.
 * For a person, an own category of the household names the household too, because a personal one can
 * have the same name.
 */
export function useStatisticsCategoryName(view: MaybeRefOrGetter<StatisticsView>) {
  const { t } = useI18n()
  const session = useSessionStore()
  const { items, label, query } = useCategories()

  function name(ids: string[]): string {
    if (ids.length === 0) return t('category.unsorted')
    const ordered = orderCategoryIds(ids, items.value, session.me?.personal_space_id ?? '')
    const found = items.value.find((item) => item.id === ordered[0])
    if (!found) return query.status.value === 'error' ? t('category.unavailable') : t('states.loading')
    const household = session.me?.household
    const elsewhere = toValue(view) === 'person' && found.name && found.space_id === household?.id
    return elsewhere ? `${label(found)} · ${household.name}` : label(found)
  }

  return { name }
}
