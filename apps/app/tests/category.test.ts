// SPDX-License-Identifier: Elastic-2.0

import { readdirSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import type { Category, Transaction } from '@fintrack/api-client'
import de from '../i18n/locales/de-DE.json'
import en from '../i18n/locales/en-US.json'
import { categoryLabel, categoryNameKey, categoryOptions, draftRule } from '../app/utils/category'
import { emptyRule, ruleInput } from '../app/utils/rule'

const t = (key: string) => key

function category(id: string, key: string | null, rest: Partial<Category> = {}): Category {
  return { id, space_id: 'space', parent_id: null, key, name: null, kind: 'spending', ...rest }
}

// The starting set as the migrations create it.
function startingKeys(): string[] {
  const folder = fileURLToPath(new URL('../../../internal/db/migrations/', import.meta.url))
  return readdirSync(folder).flatMap((file) =>
    [
      ...readFileSync(folder + file, 'utf8').matchAll(
        /\(\d+, '([a-z_.]+)', '(?:income|spending|saving|transfer|contribution)'\)/g,
      ),
    ].map((match) => match[1]!),
  )
}

describe('the names of categories', () => {
  it('has a name in both languages for every key of the starting set', () => {
    const keys = startingKeys()
    expect(keys.length).toBeGreaterThan(30)
    for (const messages of [en, de]) {
      const names: Record<string, string> = messages.categoryName
      for (const key of keys) {
        expect(names[categoryNameKey(key).replace('categoryName.', '')], key).toBeTruthy()
      }
    }
  })

  it('takes the own name, else the translated key, else Unsorted', () => {
    expect(categoryLabel(t, category('a', 'living.groceries', { name: 'Food' }))).toBe('Food')
    expect(categoryLabel(t, category('a', 'living.groceries'))).toBe('categoryName.living_groceries')
    expect(categoryLabel(t, undefined)).toBe('category.unsorted')
    const transfers = category('a', 'transfers')
    expect(categoryLabel(t, transfers, 'other')).toBe('categoryName.transfers')
    expect(categoryLabel(t, transfers, 'space')).toBe('categoryName.transfers_household')
  })

  it('lists the options in two levels', () => {
    const list = [
      category('1', null, { name: 'Living' }),
      category('2', null, { name: 'Health' }),
      category('3', null, { name: 'Food', parent_id: '1' }),
    ]
    expect(categoryOptions(list, (c) => c.name!)).toEqual([
      { value: '1', label: 'Living' },
      { value: '3', label: 'Living › Food' },
      { value: '2', label: 'Health' },
    ])
  })
})

describe('a rule', () => {
  const transaction = { counterparty_iban: 'DE1', counterparty_name: 'Shop', purpose: 'Card' } as Transaction

  it('starts from the IBAN, else the name, else the purpose', () => {
    expect(draftRule(transaction)).toEqual({ counterparty_iban: 'DE1' })
    expect(draftRule({ ...transaction, counterparty_iban: '' })).toEqual({ counterparty: 'Shop' })
    expect(draftRule({ ...transaction, counterparty_iban: '', counterparty_name: '' })).toEqual({
      purpose: 'Card',
    })
  })

  it('reads a comma as a decimal point and cleans the IBAN', () => {
    const { input } = ruleInput({
      ...emptyRule,
      category_id: 'c',
      counterparty_iban: 'de02 1203',
      amount_min: '9,50',
      amount_max: '10',
    })
    expect(input).toMatchObject({ counterparty_iban: 'DE021203', amount_min: '9.50', priority: 100 })
    expect(input?.purpose).toBeNull()
  })

  it('names what is wrong', () => {
    expect(Object.keys(ruleInput(emptyRule).errors).sort()).toEqual(['category_id', 'conditions'])
    const { input, errors } = ruleInput({
      ...emptyRule,
      category_id: 'c',
      priority: '1001',
      counterparty_iban: 'DE-1',
      amount_min: '1.00001',
      merchant_category_code: '54',
    })
    expect(input).toBeUndefined()
    expect(Object.keys(errors).sort()).toEqual([
      'amount_min',
      'counterparty_iban',
      'merchant_category_code',
      'priority',
    ])
    // Compared exactly, beyond what a float holds.
    const range = { amount_min: '900000000000000.0002', amount_max: '900000000000000.0001' }
    expect(ruleInput({ ...emptyRule, category_id: 'c', ...range }).errors).toHaveProperty('amount_max')
  })
})
