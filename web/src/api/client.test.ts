import { ApiError, ErrorCode } from '@ostendorf-cloud/govue'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { createFintrackApi } from './client'
import { createMockApi, mockOperator } from './mock'

interface Call {
  url: string
  method: string
  headers: Record<string, string>
  body: string | undefined
}

function json(status: number, body?: unknown): Response {
  return new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('createFintrackApi', () => {
  let calls: Call[]
  let respond: (call: Call) => Response

  const fetchStub = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    const call: Call = {
      url,
      method: init?.method ?? 'GET',
      headers: { ...(init?.headers as Record<string, string> | undefined) },
      body: typeof init?.body === 'string' ? init.body : undefined,
    }
    calls.push(call)
    return Promise.resolve(respond(call))
  }) as typeof globalThis.fetch

  const me = { id: 'a1', email: 'operator@example.org', csrf_token: 'csrf-0001' }

  beforeEach(() => {
    calls = []
    respond = () => json(200, me)
  })

  it('reads the CSRF token from /me and sends it on the next unsafe request', async () => {
    const api = createFintrackApi({ fetch: fetchStub })
    await api.me()
    respond = () => json(204)
    await api.logout()

    expect(calls[0]?.url).toBe('/api/v1/me')
    expect(calls[1]?.method).toBe('POST')
    expect(calls[1]?.url).toBe('/api/v1/auth/logout')
    expect(calls[1]?.headers['X-CSRF-Token']).toBe('csrf-0001')
  })

  it('sends no CSRF token on a safe request', async () => {
    const api = createFintrackApi({ fetch: fetchStub })
    await api.me()
    respond = () => json(200, { items: [] })
    await api.listAccounts()

    expect(calls[1]?.headers['X-CSRF-Token']).toBeUndefined()
  })

  it('drops the CSRF token after logout', async () => {
    const api = createFintrackApi({ fetch: fetchStub })
    await api.me()
    respond = () => json(204)
    await api.logout()
    await api.logout()

    expect(calls[2]?.headers['X-CSRF-Token']).toBeUndefined()
  })

  it('posts the login without a CSRF token', async () => {
    respond = () => json(204)
    const api = createFintrackApi({ fetch: fetchStub })
    await api.login('operator@example.org', 'secret-value')

    expect(calls[0]?.url).toBe('/api/v1/auth/login')
    expect(calls[0]?.headers['X-CSRF-Token']).toBeUndefined()
    expect(JSON.parse(calls[0]?.body ?? '{}')).toEqual({
      email: 'operator@example.org',
      password: 'secret-value',
    })
  })

  it('maps the error shape to an ApiError with code, status and message', async () => {
    respond = () =>
      json(400, {
        error: { code: 'invalid_argument', message: 'the share percent must be between 0 and 100' },
      })
    const api = createFintrackApi({ fetch: fetchStub })
    const failure = await api.patchAccount('acc-1', { share_percent: '120' }).catch((e) => e)

    expect(failure).toBeInstanceOf(ApiError)
    expect((failure as ApiError).code).toBe(ErrorCode.invalidArgument)
    expect((failure as ApiError).status).toBe(400)
    expect((failure as ApiError).message).toBe('the share percent must be between 0 and 100')
  })

  it('calls onUnauthenticated for a lost session', async () => {
    respond = () => json(401, { error: { code: 'unauthenticated', message: 'no session' } })
    const onUnauthenticated = vi.fn()
    const api = createFintrackApi({ fetch: fetchStub, onUnauthenticated })
    await expect(api.listAccounts()).rejects.toBeInstanceOf(ApiError)

    expect(onUnauthenticated).toHaveBeenCalledTimes(1)
  })

  it('does not call onUnauthenticated for a wrong login', async () => {
    respond = () => json(401, { error: { code: 'unauthenticated', message: 'wrong login' } })
    const onUnauthenticated = vi.fn()
    const api = createFintrackApi({ fetch: fetchStub, onUnauthenticated })
    const failure = await api.login('operator@example.org', 'wrong').catch((e) => e)

    expect((failure as ApiError).code).toBe(ErrorCode.unauthenticated)
    expect(onUnauthenticated).not.toHaveBeenCalled()
  })

  it('turns a 501 of a reserved route into not_implemented', async () => {
    respond = () => json(501, { error: { code: 'not_implemented', message: 'reserved' } })
    const api = createFintrackApi({ fetch: fetchStub })
    const failure = await api.listRules().catch((e) => e)

    expect((failure as ApiError).code).toBe('not_implemented')
    expect((failure as ApiError).status).toBe(501)
  })

  it('puts the filter into the query string and drops unset entries', async () => {
    respond = () => json(200, { items: [] })
    const api = createFintrackApi({ fetch: fetchStub })
    await api.listTransactions({ account_id: 'acc-1', q: 'rent', limit: 50, cursor: undefined })

    const url = new URL(calls[0]?.url ?? '', 'http://localhost')
    expect(url.pathname).toBe('/api/v1/transactions')
    expect(url.searchParams.get('account_id')).toBe('acc-1')
    expect(url.searchParams.get('q')).toBe('rent')
    expect(url.searchParams.get('limit')).toBe('50')
    expect(url.searchParams.has('cursor')).toBe(false)
  })

  it('escapes an id in the path', async () => {
    respond = () => json(200, {})
    const api = createFintrackApi({ fetch: fetchStub })
    await api.getAccount('a/b')

    expect(calls[0]?.url).toBe('/api/v1/accounts/a%2Fb')
  })
})

describe('createMockApi', () => {
  it('answers 401 from /me until the operator signed in', async () => {
    const api = createMockApi()
    await expect(api.me()).rejects.toMatchObject({ code: ErrorCode.unauthenticated })
    await api.login(mockOperator.email, mockOperator.password)
    await expect(api.me()).resolves.toMatchObject({ email: mockOperator.email })
  })

  it('refuses a wrong password', async () => {
    const api = createMockApi()
    await expect(api.login(mockOperator.email, 'wrong')).rejects.toMatchObject({
      status: 401,
    })
    expect(api.signedIn).toBe(false)
  })

  it('lets a test override one method', async () => {
    const api = createMockApi({ listAccounts: () => Promise.resolve({ items: [] }) })
    await expect(api.listAccounts()).resolves.toEqual({ items: [] })
  })
})
