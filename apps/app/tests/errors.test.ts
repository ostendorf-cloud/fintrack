// SPDX-License-Identifier: Elastic-2.0

import { ApiError, toApiError } from '@cashflut/api-client'
import { describe, expect, it } from 'vitest'
import { errorMessage, isNotFound, syncErrorKey } from '../app/utils/errors'

const problem = (code: string, extra: object = {}) =>
  toApiError(409, { title: code, status: 409, code, ...extra })

describe('errorMessage', () => {
  it.each([
    ['account_already_in_household', 'errors.code.accountAlreadyInHousehold'],
    ['account_connected', 'errors.code.accountConnected'],
    ['not_manager', 'errors.code.notManager'],
    ['shares_exceed', 'errors.code.sharesExceed'],
    ['household_exists', 'errors.code.householdExists'],
    ['application_exists', 'errors.code.applicationExists'],
    ['application_in_use', 'errors.code.applicationInUse'],
    ['application_missing', 'errors.code.applicationMissing'],
    ['application_rejected', 'errors.code.applicationRejected'],
    ['connection_not_active', 'errors.code.connectionNotActive'],
    ['bank_unavailable', 'errors.code.bankUnavailable'],
    ['bank_rate_limited', 'errors.code.bankRateLimited'],
    ['account_exists', 'errors.code.accountExists'],
    ['transaction_not_manual', 'errors.code.transactionNotManual'],
    ['preview_changed', 'errors.code.previewChanged'],
    ['import_unreadable', 'errors.code.importUnreadable'],
    ['import_wrong_account', 'errors.code.importWrongAccount'],
    ['import_too_many_rows', 'errors.code.importTooManyRows'],
    ['ai_unavailable', 'errors.code.aiUnavailable'],
    ['ai_switched_off', 'errors.code.aiSwitchedOff'],
    ['question_running', 'errors.code.questionRunning'],
  ])('has a text for %s', (code, key) => {
    expect(errorMessage(problem(code))).toEqual({ key, retryAt: null })
  })

  it('names when a sync is possible again', () => {
    const at = '2026-01-15T08:00:00Z'
    expect(errorMessage(problem('sync_limit_reached', { retry_at: at }))).toEqual({
      key: 'errors.code.syncLimitReached',
      retryAt: at,
    })
    expect(errorMessage(problem('sync_limit_reached')).key).toBe('errors.code.rateLimited')
  })

  it('has a general text for an unknown answer and for no answer', () => {
    expect(errorMessage(new ApiError(500, 'boom', null)).key).toBe('errors.code.server')
    expect(errorMessage(new TypeError('fetch')).key).toBe('errors.network')
  })

  it('knows an object that is not there', () => {
    expect(isNotFound(new ApiError(404, 'Not found', null))).toBe(true)
    expect(isNotFound(new ApiError(500, 'boom', null))).toBe(false)
  })

  it('has a text for every reason of a failed sync', () => {
    expect(syncErrorKey('consent_expired')).toBe('banks.syncError.consentExpired')
    expect(syncErrorKey('something new')).toBe('banks.syncError.internal')
  })
})
