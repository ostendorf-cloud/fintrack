// SPDX-License-Identifier: Elastic-2.0

// The filters of the transactions live in the address, so a reload and a shared link show the
// same list. A value that the API would refuse is dropped.

export interface TransactionFilters {
  account_id: string
  space_id: string
  from: string
  to: string
  q: string
  category_id: string
  /** `true` for the transactions without a category. It does not go with `category_id`. */
  unsorted: string
}

export const noFilters: TransactionFilters = {
  account_id: '',
  space_id: '',
  from: '',
  to: '',
  q: '',
  category_id: '',
  unsorted: '',
}

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

function isDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const date = new Date(`${value}T00:00:00Z`)
  return !Number.isNaN(date.getTime()) && date.toISOString().startsWith(value)
}

function first(value: unknown): string {
  const one: unknown = Array.isArray(value) ? value[0] : value
  return typeof one === 'string' ? one : ''
}

export function parseFilters(query: Record<string, unknown>): TransactionFilters {
  const id = (value: unknown) => (uuid.test(first(value)) ? first(value) : '')
  const date = (value: unknown) => (isDate(first(value)) ? first(value) : '')
  return {
    account_id: id(query.account_id),
    space_id: id(query.space_id),
    from: date(query.from),
    to: date(query.to),
    q: first(query.q).slice(0, 200),
    category_id: id(query.category_id),
    unsorted: first(query.unsorted) === 'true' && !id(query.category_id) ? 'true' : '',
  }
}

/** The filters that are set, as the query of the address and of the API. */
export function filterQuery(filters: TransactionFilters): Partial<TransactionFilters> {
  return Object.fromEntries(Object.entries(filters).filter(([, value]) => value !== ''))
}

/** The filters as the query of the API, which takes `unsorted` as a boolean. */
export function apiFilters(filters: TransactionFilters) {
  const { unsorted, ...rest } = filterQuery(filters)
  return { ...rest, unsorted: unsorted ? true : undefined }
}

export function isFiltered(filters: TransactionFilters): boolean {
  return Object.keys(filterQuery(filters)).length > 0
}
