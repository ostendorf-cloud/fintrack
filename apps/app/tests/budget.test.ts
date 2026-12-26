// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import { describe, expect, it } from 'vitest'
import {
  budgetForm,
  budgetInput,
  budgetSpending,
  budgetStateKey,
  emptyBudget,
  isSomething,
  spentLength,
  withoutSign,
} from '../app/utils/budget'

const budget: Schemas['Budget'] = {
  id: 'b',
  space_id: 'personal',
  category_id: 'own',
  category_ids: ['own', 'shared'],
  period: 'monthly',
  currency: 'EUR',
  amount: '1234.5000',
  carry_over: true,
  carried: '0.0000',
  available: '200.0000',
  spent: '50.0000',
  left: '150.0000',
  expected: null,
  state: 'ok',
  from: '2026-06',
  to: '2026-06',
}

describe('budgetForm', () => {
  it('shows the limit as the person types it', () => {
    expect(budgetForm('de-DE', budget).amount).toBe('1234,50')
    expect(budgetForm('en-US', budget).carry_over).toBe(true)
  })
})

describe('budgetInput', () => {
  const form = { ...emptyBudget(), category_id: 'own', amount: '12,50', currency: ' eur ' }

  it('reads the limit and the currency', () => {
    expect(budgetInput('de-DE', form).input).toEqual({
      category_id: 'own',
      period: 'monthly',
      amount: '12.50',
      currency: 'EUR',
      carry_over: false,
    })
  })

  it('carries nothing over in a yearly budget', () => {
    expect(budgetInput('de-DE', { ...form, period: 'yearly', carry_over: true }).input?.carry_over).toBe(
      false,
    )
  })

  it('names every field that is wrong', () => {
    const { input, errors } = budgetInput('en-US', { ...emptyBudget(), amount: '0', currency: 'E' })
    expect(input).toBeUndefined()
    expect(Object.keys(errors).sort()).toEqual(['amount', 'category_id', 'currency'])
  })
})

describe('budgetSpending', () => {
  it('opens the list of the view of the space with every category that counts', () => {
    expect(budgetSpending(budget, 'household')).toEqual({
      choice: { view: 'person', month: '2026-06', currency: 'EUR', compare: 'previous' },
      filter: {
        figure: 'spending',
        from: '2026-06',
        to: '2026-06',
        category_id: ['own', 'shared'],
        unsorted: false,
        counterparty: '',
        space_id: '',
      },
    })
    expect(budgetSpending({ ...budget, space_id: 'household' }, 'household').choice.view).toBe('household')
  })
})

describe('the figures of a budget', () => {
  it('fills the bar up to the available amount', () => {
    expect(spentLength(budget)).toBe(25)
    expect(spentLength({ spent: '300', available: '200' })).toBe(100)
    expect(spentLength({ spent: '-5', available: '200' })).toBe(0)
  })

  it('reads amounts without turning them into numbers', () => {
    expect(withoutSign('-10.0000')).toBe('10.0000')
    expect(isSomething('0.0000')).toBe(false)
    expect(isSomething('0.0100')).toBe(true)
  })

  it('has a text for each state', () => {
    expect(budgetStateKey('tight')).toBe('budgets.state.tight')
  })
})
