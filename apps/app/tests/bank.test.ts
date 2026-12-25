// SPDX-License-Identifier: Elastic-2.0

import type { BankConnection } from '@fintrack/api-client'
import { describe, expect, it } from 'vitest'
import {
  consentNotice,
  looksLikePrivateKey,
  parseConsentResult,
  parseCountry,
  syncBlockedUntil,
} from '../app/utils/bank'

describe('bank access', () => {
  it('blocks a sync only until the time of the limit', () => {
    const connection = { next_sync_possible_at: '2026-01-15T08:00:00Z' } as BankConnection
    expect(syncBlockedUntil(connection, Date.parse('2026-01-15T07:00:00Z'))).toBe('2026-01-15T08:00:00Z')
    expect(syncBlockedUntil(connection, Date.parse('2026-01-15T09:00:00Z'))).toBeNull()
  })

  it('warns from 14 days before the end of a consent', () => {
    const now = Date.parse('2026-01-01T00:00:00Z')
    const notice = (state: BankConnection['state'], days: number | null) =>
      consentNotice(
        {
          state,
          consent_expires_at: days === null ? null : new Date(now + days * 86_400_000).toISOString(),
        } as BankConnection,
        now,
      )
    expect(notice('active', 15)).toBeNull()
    expect(notice('active', 14)).toBe('ending')
    expect(notice('active', 0)).toBe('ended')
    expect(notice('active', -1)).toBe('ended')
    expect(notice('active', null)).toBeNull()
    expect(notice('expired', -1)).toBe('ended')
    expect(notice('revoked', 100)).toBe('ended')
    expect(notice('pending', null)).toBeNull()
  })

  it('reads a country and a consent result', () => {
    expect(parseCountry(' de ')).toBe('DE')
    expect(parseCountry('DEU')).toBeNull()
    expect(parseConsentResult('refused')).toBe('refused')
    expect(parseConsentResult('other')).toBeNull()
  })

  it('accepts only a private key that the API takes', () => {
    const block = (body: string) => `-----BEGIN PRIVATE KEY-----\n${body}\n`
    expect(looksLikePrivateKey(block('abc'))).toBe(true)
    expect(looksLikePrivateKey('-----BEGIN CERTIFICATE-----')).toBe(false)
    expect(looksLikePrivateKey(block('a'.repeat(10_000)))).toBe(false)
  })
})
