// SPDX-License-Identifier: Elastic-2.0

import { ApiError, type ErrorCode } from '@cashflut/api-client'
import { messageKey } from './message-key'

// The keys are declared with messageKey, so that the i18n check can see them.
const byCode: Record<ErrorCode, string> = {
  invalid_request: messageKey('errors.code.invalidRequest'),
  unauthenticated: messageKey('errors.code.unauthenticated'),
  forbidden: messageKey('errors.code.forbidden'),
  not_found: messageKey('errors.code.notFound'),
  method_not_allowed: messageKey('errors.code.server'),
  too_large: messageKey('errors.code.tooLarge'),
  rate_limited: messageKey('errors.code.rateLimited'),
  internal: messageKey('errors.code.server'),
  unavailable: messageKey('errors.code.unavailable'),
  household_exists: messageKey('errors.code.householdExists'),
  account_already_in_household: messageKey('errors.code.accountAlreadyInHousehold'),
  account_connected: messageKey('errors.code.accountConnected'),
  not_manager: messageKey('errors.code.notManager'),
  shares_exceed: messageKey('errors.code.sharesExceed'),
  application_exists: messageKey('errors.code.applicationExists'),
  application_in_use: messageKey('errors.code.applicationInUse'),
  application_missing: messageKey('errors.code.applicationMissing'),
  application_rejected: messageKey('errors.code.applicationRejected'),
  connection_not_active: messageKey('errors.code.connectionNotActive'),
  sync_limit_reached: messageKey('errors.code.syncLimitReached'),
  bank_unavailable: messageKey('errors.code.bankUnavailable'),
  bank_rate_limited: messageKey('errors.code.bankRateLimited'),
  account_exists: messageKey('errors.code.accountExists'),
  transaction_not_manual: messageKey('errors.code.transactionNotManual'),
  preview_changed: messageKey('errors.code.previewChanged'),
  import_unreadable: messageKey('errors.code.importUnreadable'),
  import_wrong_account: messageKey('errors.code.importWrongAccount'),
  import_too_many_rows: messageKey('errors.code.importTooManyRows'),
  category_in_use: messageKey('errors.code.categoryInUse'),
  category_fixed: messageKey('errors.code.categoryFixed'),
  limit_reached: messageKey('errors.code.limitReached'),
  budget_exists: messageKey('errors.code.budgetExists'),
  goal_account_used: messageKey('errors.code.goalAccountUsed'),
  project_closed: messageKey('errors.code.projectClosed'),
  ai_unavailable: messageKey('errors.code.aiUnavailable'),
  ai_switched_off: messageKey('errors.code.aiSwitchedOff'),
  question_running: messageKey('errors.code.questionRunning'),
}

export interface ErrorMessage {
  key: string
  /** When the limit of syncs ends. Only set for `sync_limit_reached`. */
  retryAt: string | null
}

/** The message of a failed request: one text per error code, one for an unreachable API. */
export function errorMessage(error: unknown): ErrorMessage {
  if (!(error instanceof ApiError)) return { key: messageKey('errors.network'), retryAt: null }
  const retryAt = error.code === 'sync_limit_reached' ? (error.problem?.retry_at ?? null) : null
  if (error.code === 'sync_limit_reached' && !retryAt) {
    return { key: messageKey('errors.code.rateLimited'), retryAt: null }
  }
  return { key: (error.code && byCode[error.code]) || messageKey('errors.code.server'), retryAt }
}

export function isNotFound(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 404 || error.status === 400)
}

const bySyncError: Record<string, string> = {
  consent_expired: messageKey('banks.syncError.consentExpired'),
  consent_revoked: messageKey('banks.syncError.consentRevoked'),
  consent_renewed: messageKey('banks.syncError.consentRenewed'),
  bank_rate_limited: messageKey('banks.syncError.bankRateLimited'),
  bank_unavailable: messageKey('banks.syncError.bankUnavailable'),
  internal: messageKey('banks.syncError.internal'),
}

/** The message key of the reason why the last sync failed. */
export function syncErrorKey(code: string | null): string {
  return (code && bySyncError[code]) || messageKey('banks.syncError.internal')
}
