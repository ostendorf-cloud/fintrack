// SPDX-License-Identifier: Elastic-2.0

// The choice of the statistics lives in the address, as the filters of the transactions do, so a
// reload, a shared link and the way back from a list show the same figures.

export const views = ['person', 'household'] as const
export const comparisons = ['previous', 'last_year', 'average'] as const
export const figures = ['income', 'spending', 'remaining', 'saved'] as const

export type StatisticsView = (typeof views)[number]
export type Comparison = (typeof comparisons)[number]
export type Figure = (typeof figures)[number]

export interface StatisticsChoice {
  view: StatisticsView
  /** `YYYY-MM` */
  month: string
  /** Empty for the first currency there is. */
  currency: string
  compare: Comparison
}

/** The transactions behind a figure, as the address of the list names them. */
export interface FigureFilter {
  figure: Figure
  from: string
  to: string
  /** The categories of one entry: one, or two when both spaces have it. */
  category_id: string[]
  unsorted: boolean
  counterparty: string
  /** Only the accounts of this space, empty for all. */
  space_id: string
}

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

function all(value: unknown): string[] {
  const list: unknown[] = Array.isArray(value) ? value : [value]
  return list.filter((one): one is string => typeof one === 'string')
}

const first = (value: unknown) => all(value)[0] ?? ''

function oneOf<T extends string>(value: unknown, allowed: readonly T[], fallback: T): T {
  return allowed.find((item) => item === first(value)) ?? fallback
}

export function isMonth(value: string): boolean {
  return /^(19|[2-9]\d)\d{2}-(0[1-9]|1[0-2])$/.test(value)
}

/** The month `n` months after this one, or before it for a negative `n`. */
export function addMonths(month: string, n: number): string {
  const [year = 0, number = 1] = month.split('-').map(Number)
  const total = year * 12 + number - 1 + n
  return `${Math.floor(total / 12)}-${String((total % 12) + 1).padStart(2, '0')}`
}

/**
 * The choice of an address. A value that is not valid falls back: the view person, the running
 * month, the first currency and the previous month. Without a household there is only the view
 * person.
 */
export function parseChoice(
  query: Record<string, unknown>,
  running: string,
  hasHousehold: boolean,
): StatisticsChoice {
  const month = first(query.month)
  return {
    view: hasHousehold ? oneOf(query.view, views, 'person') : 'person',
    month: isMonth(month) && month <= running ? month : running,
    currency: /^[A-Z]{3}$/.test(first(query.currency)) ? first(query.currency) : '',
    compare: oneOf(query.compare, comparisons, 'previous'),
  }
}

/** The choice as the query of the address. */
export function choiceQuery(choice: StatisticsChoice): Record<string, string> {
  return Object.fromEntries(Object.entries(choice).filter(([, value]) => value !== ''))
}

export function parseFigure(query: Record<string, unknown>, month: string): FigureFilter {
  const from = first(query.from)
  const to = first(query.to)
  const span = isMonth(from) && isMonth(to) && from <= to
  const category_id = all(query.category_id)
    .filter((id) => uuid.test(id))
    .slice(0, 10)
  return {
    figure: oneOf(query.figure, figures, 'spending'),
    from: span ? from : month,
    to: span ? to : month,
    category_id,
    unsorted: category_id.length === 0 && first(query.unsorted) === 'true',
    counterparty: first(query.counterparty).slice(0, 1000),
    space_id: uuid.test(first(query.space_id)) ? first(query.space_id) : '',
  }
}

/** The filter of a figure as the query of the address. */
export function figureQuery(filter: FigureFilter): Record<string, string | string[]> {
  return {
    figure: filter.figure,
    from: filter.from,
    to: filter.to,
    ...(filter.category_id.length > 0 ? { category_id: filter.category_id } : {}),
    ...(filter.unsorted ? { unsorted: 'true' } : {}),
    ...(filter.counterparty ? { counterparty: filter.counterparty } : {}),
    ...(filter.space_id ? { space_id: filter.space_id } : {}),
  }
}

/** The filter of a figure of one month, or of a span of months. */
export function figureFilter(
  figure: Figure,
  from: string,
  part: Partial<Omit<FigureFilter, 'figure' | 'from'>> = {},
): FigureFilter {
  return { figure, from, to: from, category_id: [], unsorted: false, counterparty: '', space_id: '', ...part }
}

/** The months a comparison takes, or null for an average without a full month. */
export function comparedMonths(
  month: string,
  compare: Comparison,
  averageMonths: number,
): { from: string; to: string } | null {
  if (compare === 'average') {
    if (averageMonths < 1) return null
    return { from: addMonths(month, -averageMonths), to: addMonths(month, -1) }
  }
  const one = addMonths(month, compare === 'previous' ? -1 : -12)
  return { from: one, to: one }
}

/** The categories of an entry with the one of the personal space first: it names the entry. */
export function orderCategoryIds(
  ids: string[],
  categories: { id: string; space_id: string }[],
  personalSpaceId: string,
): string[] {
  const own = (id: string) =>
    categories.some((item) => item.id === id && item.space_id === personalSpaceId) ? 0 : 1
  return [...ids].sort((a, b) => own(a) - own(b) || a.localeCompare(b))
}

/**
 * The length of each bar in percent of the longest one. An amount below zero has no length. A bar is
 * the one place where an amount becomes a number.
 */
export function barLengths(amounts: string[]): number[] {
  const values = amounts.map((amount) => Math.max(Number(amount), 0))
  const longest = Math.max(...values, 0)
  return values.map((value) => (longest > 0 ? (value / longest) * 100 : 0))
}
