// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { pickTransactionsStatus, pickViewStatus } from '../app/composables/useViewState'

describe('pickViewStatus', () => {
  it('shows a skeleton while the first answer is on its way', () => {
    expect(pickViewStatus('pending', 0)).toBe('loading')
  })

  it('shows the empty state when there is nothing to show', () => {
    expect(pickViewStatus('success', 0)).toBe('empty')
  })

  it('shows the error when nothing else is there', () => {
    expect(pickViewStatus('error', 0)).toBe('error')
  })

  it('keeps the content when a refresh fails', () => {
    expect(pickViewStatus('error', 1)).toBe('content')
    expect(pickViewStatus('success', 1)).toBe('content')
  })
})

describe('transactions', () => {
  const list = (status: 'pending' | 'error' | 'success', count = 0) => ({ status, count })

  it('is empty only when both lists are', () => {
    expect(pickTransactionsStatus(list('success'), list('success'))).toBe('empty')
    expect(pickTransactionsStatus(list('success'), list('success', 1))).toBe('content')
    expect(pickTransactionsStatus(list('success'), list('pending'))).toBe('loading')
  })

  it('keeps the view when only the pending read fails', () => {
    expect(pickTransactionsStatus(list('success', 2), list('error'))).toBe('content')
    expect(pickTransactionsStatus(list('success'), list('error'))).toBe('content')
    expect(pickTransactionsStatus(list('error'), list('success'))).toBe('error')
  })
})
