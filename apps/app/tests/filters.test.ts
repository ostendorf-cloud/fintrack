// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { filterQuery, isFiltered, noFilters, parseFilters } from '../app/utils/filters'

const id = '01970000-0000-7000-8000-000000000001'

describe('filters of the address', () => {
  it('reads every filter', () => {
    const query = { account_id: id, space_id: id, from: '2026-01-01', to: '2026-01-31', q: 'bakery' }
    expect(parseFilters(query)).toEqual(query)
  })

  it('drops what the API would refuse', () => {
    const query = { account_id: 'x', space_id: '', from: '2026-02-30', to: 'soon', q: ['a', 'b'] }
    expect(parseFilters(query)).toEqual({ ...noFilters, q: 'a' })
    expect(parseFilters({ q: 'x'.repeat(300) }).q).toHaveLength(200)
  })

  it('writes only the filters that are set', () => {
    expect(filterQuery({ ...noFilters, q: 'rent' })).toEqual({ q: 'rent' })
    expect(isFiltered(noFilters)).toBe(false)
  })
})
