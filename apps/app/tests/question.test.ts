// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { failureKey, isRunning, searchLink, sumLink, type ConversationQuery } from '../app/utils/question'
import { figureQuery, parseFigure } from '../app/utils/statistics'

const space = '01970000-0000-7000-8000-000000000001'
const category = '01970000-0000-7000-8000-000000000002'

const query: ConversationQuery = {
  tool: 'compare_periods',
  view: 'person',
  from: '2026-06',
  to: '2026-08',
  compare_from: '2025-06',
  compare_to: '2025-08',
  category_ids: [],
  text: '',
  space_id: null,
  truncated: false,
  totals: [],
  categories: [],
  contracts: [],
  contract_totals: [],
  transactions: [],
  search_totals: [],
}

describe('sumLink', () => {
  it('names the period, and the compared one', () => {
    expect(sumLink(query, 'EUR', 'spending', null).query).toEqual({
      view: 'person',
      currency: 'EUR',
      figure: 'spending',
      from: '2026-06',
      to: '2026-08',
    })
    expect(sumLink(query, 'EUR', 'spending', null, true).query).toMatchObject({
      from: '2025-06',
      to: '2025-08',
    })
  })

  it('takes the categories of the row, else those of the query, and Unsorted for a row without one', () => {
    const limited = { ...query, category_ids: [category], space_id: space }
    expect(sumLink(limited, 'EUR', 'spending', null).query).toMatchObject({
      category_id: [category],
      space_id: space,
    })
    expect(sumLink(query, 'EUR', 'spending', { category_ids: [category] }).query.category_id).toEqual([
      category,
    ])
    expect(sumLink(query, 'EUR', 'spending', { category_ids: [] }).query.unsorted).toBe('true')
  })
})

describe('searchLink', () => {
  it('names the text, the days and the space', () => {
    const search = { ...query, text: 'Bakery', from: '2026-06-01', to: '', space_id: space }
    expect(searchLink(search)).toEqual({
      path: '/transactions',
      query: { q: 'Bakery', from: '2026-06-01', space_id: space },
    })
  })
})

describe('the space of a list behind a figure', () => {
  it('lives in the address, and only as an ID', () => {
    const filter = parseFigure({ space_id: space }, '2026-06')
    expect(filter.space_id).toBe(space)
    expect(figureQuery(filter).space_id).toBe(space)
    expect(parseFigure({ space_id: 'x' }, '2026-06').space_id).toBe('')
  })
})

describe('questions', () => {
  it('say why they failed, also for an unknown code', () => {
    expect(failureKey('budget_spent')).toBe('questions.failed.budgetSpent')
    expect(failureKey(null)).toBe('questions.failed.interrupted')
  })

  it('know whether one runs', () => {
    expect(isRunning([{ state: 'answered' }, { state: 'running' }])).toBe(true)
    expect(isRunning([{ state: 'failed' }])).toBe(false)
  })
})
