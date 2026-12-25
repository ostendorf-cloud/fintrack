// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import type { Contract, ContractSuggestion } from '@cashflut/api-client'
import { contractForm, contractInput, emptyContract, suggestionForm } from '../app/utils/contract'

const accounts = [
  { id: 'euro', currency: 'EUR' },
  { id: 'dollar', currency: 'USD' },
]

const contract: Contract = {
  id: 'c',
  space_id: 's',
  account_id: 'euro',
  name: 'Phone',
  amount: '12.9900',
  my_amount: '12.99',
  currency: 'EUR',
  interval: 'monthly',
  next_due_on: '2026-02-05',
  notice_count: 3,
  notice_unit: 'month',
  ends_on: '2026-12-31',
  renewal_months: 12,
  price_note: 'Raised in January',
  saving: false,
  counterparty_name: 'Phone Ltd',
  counterparty_iban: 'DE02120300000000202051',
  last_charge_on: '2026-01-05',
  cancel_by: '2026-09-30',
  ended: false,
}

describe('the form of a contract', () => {
  it('sends a contract as it was read', () => {
    const { input, errors } = contractInput('de-DE', contractForm('de-DE', contract), accounts)
    expect(errors).toEqual({})
    const { id, space_id, my_amount, last_charge_on, cancel_by, ended, ...values } = contract
    expect(input).toEqual({ ...values, amount: '12.99' })
  })

  it('confirms a suggestion with its values', () => {
    const suggestion: ContractSuggestion = {
      id: 't',
      space_id: 's',
      account_id: 'euro',
      name: 'x'.repeat(150),
      counterparty_name: 'x'.repeat(150),
      counterparty_iban: '',
      amount: '7.0000',
      currency: 'CHF',
      interval: 'yearly',
      charges: 2,
      last_charge_on: '2026-01-05',
      next_due_on: '2027-01-05',
      unconfirmed: true,
      saving: true,
    }
    const { input } = contractInput('en-US', suggestionForm('en-US', suggestion), accounts)
    expect(input).toMatchObject({ amount: '7.00', currency: 'CHF', interval: 'yearly', saving: true })
    expect(input?.name).toHaveLength(100)
  })

  it('refuses a due date more than 10 years back', () => {
    const form = { ...contractForm('en-US', contract), next_due_on: '1925-01-01' }
    expect(contractInput('en-US', form, accounts).errors.next_due_on).toBe('contracts.error.dueTooOld')
  })

  it('takes the currency of the account by hand and after a change of the account', () => {
    const form = {
      ...emptyContract(),
      account_id: 'dollar',
      name: 'a',
      amount: '1',
      next_due_on: '2026-01-01',
    }
    expect(contractInput('en-US', form, accounts).input?.currency).toBe('USD')
    const moved = { ...contractForm('en-US', contract), account_id: 'dollar' }
    expect(contractInput('en-US', moved, accounts).input?.currency).toBe('USD')
  })

  it('leaves out an empty notice period and a renewal that is off', () => {
    const form = { ...contractForm('en-US', contract), notice_count: '', renews: false, ends_on: '' }
    expect(contractInput('en-US', form, accounts).input).toMatchObject({
      notice_count: null,
      notice_unit: null,
      ends_on: null,
      renewal_months: null,
    })
  })

  it('names every field that is wrong', () => {
    const form = {
      ...emptyContract(),
      amount: '0',
      notice_count: '366',
      counterparty_iban: 'DE-1',
      renews: true,
    }
    const { input, errors } = contractInput('en-US', { ...form, renewal_months: '0' }, accounts)
    expect(input).toBeUndefined()
    expect(Object.keys(errors).sort()).toEqual([
      'account_id',
      'amount',
      'counterparty_iban',
      'ends_on',
      'name',
      'next_due_on',
      'notice_count',
      'renewal_months',
    ])
  })
})
