// SPDX-License-Identifier: Elastic-2.0

import type { BankConnection } from '@cashflut/api-client'

/** When the next sync of a connection is possible, or null when it is possible now. */
export function syncBlockedUntil(connection: BankConnection, now: number): string | null {
  const at = connection.next_sync_possible_at
  return at && Date.parse(at) > now ? at : null
}

/**
 * How long before the end of a consent the app warns. The server sends its push as early:
 * consentWarning in internal/push/push.go.
 */
const consentWarning = 14 * 86_400_000

export type ConsentNotice = 'ending' | 'ended'

/** Whether a person has to renew the consent of a connection: soon, now or not. */
export function consentNotice(connection: BankConnection, now: number): ConsentNotice | null {
  if (connection.state === 'expired' || connection.state === 'revoked') return 'ended'
  if (connection.state !== 'active' || !connection.consent_expires_at) return null
  const left = Date.parse(connection.consent_expires_at) - now
  if (left <= 0) return 'ended'
  return left <= consentWarning ? 'ending' : null
}

export function isSyncing(connection: BankConnection): boolean {
  return connection.last_run?.state === 'queued' || connection.last_run?.state === 'running'
}

/** A country as two capital letters, or null. */
export function parseCountry(value: unknown): string | null {
  const text = typeof value === 'string' ? value.trim().toUpperCase() : ''
  return /^[A-Z]{2}$/.test(text) ? text : null
}

export type ConsentResult = 'connected' | 'refused' | 'failed'

/** The result that the return from the bank puts into the address. */
export function parseConsentResult(value: unknown): ConsentResult | null {
  return value === 'connected' || value === 'refused' || value === 'failed' ? value : null
}

/** The most characters that the API takes for a private key. */
export const maxKeyLength = 10_000

/** True for a file that can be the private key: a PEM block of a private key. */
export function looksLikePrivateKey(text: string): boolean {
  return text.length <= maxKeyLength && /-----BEGIN [A-Z ]*PRIVATE KEY-----/.test(text)
}
