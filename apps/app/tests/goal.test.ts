// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { emptyGoal, goalAccounts, goalCurrencies, goalForm, goalInput, savedLength } from '../app/utils/goal'

const goal = {
  id: 'g',
  space_id: 's',
  name: 'Holiday',
  amount: '1500.0000',
  currency: 'EUR',
  due_on: '2027-06-01',
  account_id: null,
  saved: '600.5000',
  missing: '899.5000',
  per_month: '150.00',
  state: 'open' as const,
}

describe('goalForm', () => {
  it('saves a goal by hand unchanged', () => {
    const { input } = goalInput('de-DE', goalForm('de-DE', goal))
    expect(input).toEqual({
      name: 'Holiday',
      amount: '1500.00',
      currency: 'EUR',
      due_on: '2027-06-01',
      account_id: null,
      saved: '600.50',
    })
  })

  it('asks for an account again when the goal lost it', () => {
    const form = goalForm('en-US', { ...goal, saved: null, state: 'unlinked' })
    expect(form).toMatchObject({ source: 'account', account_id: '' })
    expect(goalInput('en-US', form).errors.account_id).toBeDefined()
  })
})

describe('goalInput', () => {
  it('names every field that is wrong', () => {
    const form = { ...emptyGoal(), currency: 'E', source: 'manual' as const }
    expect(Object.keys(goalInput('en-US', form).errors).sort()).toEqual([
      'amount',
      'currency',
      'name',
      'saved',
    ])
  })

  it('takes nothing saved and no date', () => {
    const form = { ...emptyGoal(), name: ' Car ', amount: '10', source: 'manual' as const, saved: '0' }
    expect(goalInput('en-US', form).input).toMatchObject({ name: 'Car', saved: '0', due_on: null })
  })
})

describe('goalAccounts', () => {
  const account = (id: string, kind: string, currency: string, space: string) =>
    ({ id, kind, currency, space: { id: space } }) as never
  const accounts = [
    account('own', 'savings', 'EUR', 'me'),
    account('joint', 'current', 'EUR', 'home'),
    account('loan', 'loan', 'EUR', 'me'),
    account('dollars', 'savings', 'USD', 'me'),
  ]
  const ids = (list: { id: string }[]) => list.map((item) => item.id)

  it('offers a person their own and the shared accounts', () => {
    expect(ids(goalAccounts(accounts, 'me', false, 'eur'))).toEqual(['own', 'joint'])
  })

  it('offers a household only its accounts', () => {
    expect(ids(goalAccounts(accounts, 'home', true, 'EUR'))).toEqual(['joint'])
  })
})

describe('figures', () => {
  it('fills the bar from the amount on', () => {
    expect(savedLength({ saved: '750', amount: '1500' })).toBe(50)
    expect(savedLength({ saved: '1600', amount: '1500' })).toBe(100)
    expect(savedLength({ saved: null, amount: '1500' })).toBe(0)
  })

  it('lists the currencies that need an amount per month', () => {
    expect(
      goalCurrencies([goal, { currency: 'USD', per_month: null }, { currency: 'CHF', per_month: '1.00' }]),
    ).toEqual(['CHF', 'EUR'])
  })
})
