// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import {
  budgetLength,
  emptyProject,
  parts,
  projectChoices,
  projectForm,
  projectInput,
  projectOfSpace,
  sumResults,
} from '../app/utils/project'

const project = {
  id: 'p',
  space_id: 's',
  name: 'Holiday',
  starts_on: '2026-07-01',
  ends_on: null,
  budget: { amount: '500.0000', currency: 'EUR' },
  budget_left: '400.0000',
  closed_at: null,
  transactions: 2,
  spent: [
    { currency: 'EUR', amount: '100.0000' },
    { currency: 'USD', amount: '900.0000' },
  ],
}

describe('projectForm', () => {
  it('saves a project unchanged', () => {
    const { input } = projectInput('de-DE', projectForm('de-DE', project))
    expect(input).toEqual({
      name: 'Holiday',
      starts_on: '2026-07-01',
      ends_on: null,
      budget: { amount: '500.00', currency: 'EUR' },
    })
  })
})

describe('projectInput', () => {
  it('needs no budget, and then no currency', () => {
    const { input } = projectInput('en-US', { ...emptyProject(), name: ' Move ', currency: '' })
    expect(input).toEqual({ name: 'Move', starts_on: null, ends_on: null, budget: null })
  })

  it('names what is wrong', () => {
    const { input, errors } = projectInput('en-US', {
      name: ' ',
      starts_on: '2026-02-02',
      ends_on: '2026-02-01',
      amount: '0',
      currency: 'e',
    })
    expect(input).toBeUndefined()
    expect(Object.keys(errors).sort()).toEqual(['amount', 'currency', 'ends_on', 'name'])
  })
})

describe('budgetLength', () => {
  it('counts only the currency of the budget and ends at a full bar', () => {
    expect(budgetLength(project)).toBe(20)
    expect(budgetLength({ ...project, spent: [{ currency: 'EUR', amount: '900' }] })).toBe(100)
    expect(budgetLength({ ...project, budget: null })).toBe(0)
  })
})

describe('the choice of a project', () => {
  const closed = { ...project, id: 'c', closed_at: '2026-01-01T00:00:00Z' }
  const elsewhere = { ...project, id: 'e', space_id: 'other' }
  const all = [project, closed, elsewhere]

  it('offers the open ones of the space and the current one', () => {
    expect(projectChoices(all, 's', '').map((item) => item.id)).toEqual(['p'])
    expect(projectChoices(all, 's', 'c').map((item) => item.id)).toEqual(['p', 'c'])
  })

  it('finds the project of a space', () => {
    expect(projectOfSpace(all, ['e', 'c'], 's')).toBe('c')
    expect(projectOfSpace(all, [], 's')).toBe('')
  })
})

describe('a large selection', () => {
  it('goes in parts and reports them as one', () => {
    expect(parts(Array.from({ length: 205 }, (_, n) => n)).map((part) => part.length)).toEqual([100, 100, 5])
    expect(
      sumResults([
        { changed: 1, moved: 1, skipped: [{ reason: 'not_household', count: 2 }] },
        { changed: 2, moved: 0, skipped: [{ reason: 'not_household', count: 3 }] },
      ]),
    ).toEqual({ changed: 3, moved: 1, skipped: [{ reason: 'not_household', count: 5 }] })
  })
})
