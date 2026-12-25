// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { sameAmount } from '../app/utils/amount'
import {
  addMonths,
  barLengths,
  choiceQuery,
  comparedMonths,
  figureFilter,
  figureQuery,
  orderCategoryIds,
  parseChoice,
  parseFigure,
} from '../app/utils/statistics'

const one = '01970000-0000-7000-8000-000000000001'
const two = '01970000-0000-7000-8000-000000000002'

describe('the choice in the address', () => {
  const fallback = { view: 'person', month: '2026-12', currency: '', compare: 'previous' }

  it('falls back for every value that is not valid', () => {
    expect(parseChoice({}, '2026-12', true)).toEqual(fallback)
    const bad = { view: 'all', month: '2026-13', currency: 'eur', compare: 'year' }
    expect(parseChoice(bad, '2026-12', true)).toEqual(fallback)
    // A month after the running one has no figures.
    expect(parseChoice({ month: '2027-01' }, '2026-12', true).month).toBe('2026-12')
  })

  it('keeps a valid choice, and the household only for a person with one', () => {
    const query = { view: 'household', month: '2025-02', currency: 'USD', compare: 'average' }
    expect(parseChoice(query, '2026-12', true)).toEqual(query)
    expect(choiceQuery(parseChoice(query, '2026-12', true))).toEqual(query)
    expect(parseChoice(query, '2026-12', false).view).toBe('person')
    expect(choiceQuery(parseChoice({}, '2026-12', true))).not.toHaveProperty('currency')
  })
})

describe('months', () => {
  it('counts over a change of the year', () => {
    expect(addMonths('2026-01', -1)).toBe('2025-12')
    expect(addMonths('2025-12', 1)).toBe('2026-01')
    expect(addMonths('2026-03', -12)).toBe('2025-03')
    expect(addMonths('2026-03', -27)).toBe('2023-12')
  })

  it('names the months of a comparison', () => {
    expect(comparedMonths('2026-01', 'previous', 3)).toEqual({ from: '2025-12', to: '2025-12' })
    expect(comparedMonths('2026-01', 'last_year', 0)).toEqual({ from: '2025-01', to: '2025-01' })
    expect(comparedMonths('2026-01', 'average', 3)).toEqual({ from: '2025-10', to: '2025-12' })
    expect(comparedMonths('2026-01', 'average', 0)).toBeNull()
  })
})

describe('the link of a figure', () => {
  it('comes back as it was written', () => {
    for (const filter of [
      figureFilter('income', '2026-01'),
      figureFilter('spending', '2025-10', { to: '2025-12', category_id: [one, two] }),
      figureFilter('spending', '2026-01', { unsorted: true }),
      figureFilter('spending', '2026-01', { counterparty: 'Corner & Co' }),
    ]) {
      expect(parseFigure(figureQuery(filter), '2026-06')).toEqual(filter)
    }
  })

  it('drops what the API would refuse', () => {
    const query = { figure: 'all', from: '2026-02', to: '2026-01', category_id: 'x', unsorted: 'yes' }
    expect(parseFigure(query, '2026-06')).toEqual(figureFilter('spending', '2026-06'))
    expect(parseFigure({ category_id: one, unsorted: 'true' }, '2026-06').unsorted).toBe(false)
  })
})

describe('figures', () => {
  it('puts the category of the personal space first', () => {
    const categories = [
      { id: one, space_id: 'household' },
      { id: two, space_id: 'personal' },
    ]
    expect(orderCategoryIds([one, two], categories, 'personal')).toEqual([two, one])
  })

  it('measures bars by the longest one, and gives none below zero', () => {
    expect(barLengths(['50.00', '25.00', '-5.00'])).toEqual([100, 50, 0])
    expect(barLengths(['0', '0'])).toEqual([0, 0])
  })

  it('compares amounts whatever their scale', () => {
    expect(sameAmount('-10.0100', '-10.01')).toBe(true)
    expect(sameAmount('100.0000', '100')).toBe(true)
    expect(sameAmount('-5.01', '-10.0100')).toBe(false)
    expect(sameAmount('10', '100')).toBe(false)
  })
})
