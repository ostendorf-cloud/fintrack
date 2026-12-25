// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { isIban, normalizeIban, today } from '../app/utils/entry'
import { uploadForm } from '../app/utils/upload'

describe('today and IBAN', () => {
  it('is the day of the local clock', () => {
    expect(today(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05')
  })

  it('checks the number of an IBAN', () => {
    expect(isIban(normalizeIban('de89 3704 0044 0532 0130 00'))).toBe(true)
    expect(isIban('DE89370400440532013001')).toBe(false)
    expect(isIban('DE89')).toBe(false)
  })
})

describe('uploadForm', () => {
  it('sends text as it is and everything else as JSON', () => {
    const form = uploadForm(new File(['a'], 'a.csv'), {
      digest: 'abc',
      include: [3],
      keep_mapping: true,
      mapping: undefined,
    })
    expect([...form.keys()]).toEqual(['file', 'digest', 'include', 'keep_mapping'])
    expect(form.get('include')).toBe('[3]')
    expect(form.get('keep_mapping')).toBe('true')
  })
})
