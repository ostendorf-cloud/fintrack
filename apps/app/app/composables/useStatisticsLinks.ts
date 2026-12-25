// SPDX-License-Identifier: Elastic-2.0

/** The addresses of the statistics and of the lists behind their figures, with the same choice. */
export function useStatisticsLinks(choice: MaybeRefOrGetter<StatisticsChoice>) {
  const localePath = useLocalePath()

  const page = () => localePath({ path: '/statistics', query: choiceQuery(toValue(choice)) })
  const list = (filter: FigureFilter) =>
    localePath({
      path: '/statistics/transactions',
      query: { ...choiceQuery(toValue(choice)), ...figureQuery(filter) },
    })

  return { page, list }
}
