import { ApiError, ErrorCode } from '@ostendorf-cloud/govue'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { createFintrackApi, isPayloadTooLarge, isRateLimited } from './client'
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

  it('posts a new rule as JSON with the CSRF token', async () => {
    const api = createFintrackApi({ fetch: fetchStub })
    await api.me()
    const rule = {
      match: { creditor: 'Corner Market' },
      category_id: 'c1',
      project_id: null,
      tax_flag: null,
      priority: 100,
    }
    respond = () => json(201, { id: 'r1', ...rule })
    await expect(api.createRule(rule)).resolves.toMatchObject({ id: 'r1' })

    expect(calls[1]?.method).toBe('POST')
    expect(calls[1]?.url).toBe('/api/v1/rules')
    expect(calls[1]?.headers['X-CSRF-Token']).toBe('csrf-0001')
    expect(JSON.parse(calls[1]?.body ?? '{}')).toEqual(rule)
  })

  it('reads one project and the balances of an account with a cursor', async () => {
    const api = createFintrackApi({ fetch: fetchStub })
    respond = () => json(200, { id: 'p1' })
    await api.getProject('p1')
    respond = () => json(200, { items: [] })
    await api.listBalances('a1', { from: '2026-01-01', cursor: 'next' })

    expect(calls[0]?.url).toBe('/api/v1/projects/p1')
    expect(calls[1]?.url).toContain('/api/v1/accounts/a1/balances?')
    expect(calls[1]?.url).toContain('from=2026-01-01')
    expect(calls[1]?.url).toContain('cursor=next')
  })

  it('builds the tax export URL without a request', () => {
    const api = createFintrackApi({ fetch: fetchStub })

    expect(api.taxExportUrl(2026)).toBe('/api/v1/tax/2026/export')
    expect(calls).toHaveLength(0)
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

  it('filters transactions by tag_id', async () => {
    respond = () => json(200, { items: [] })
    const api = createFintrackApi({ fetch: fetchStub })
    await api.listTransactions({ tag_id: 'tag-1' })

    const url = new URL(calls[0]?.url ?? '', 'http://localhost')
    expect(url.searchParams.get('tag_id')).toBe('tag-1')
  })

  it('patches tag_ids and null clears a field', async () => {
    respond = () => json(200, {})
    const api = createFintrackApi({ fetch: fetchStub })
    await api.patchTransaction('tx-1', { tag_ids: ['t1', 't2'], category_id: null })

    expect(calls[0]?.method).toBe('PATCH')
    expect(calls[0]?.url).toBe('/api/v1/transactions/tx-1')
    expect(JSON.parse(calls[0]?.body ?? '{}')).toEqual({ tag_ids: ['t1', 't2'], category_id: null })
  })

  it('creates and deletes a manual transaction', async () => {
    respond = () => json(201, {})
    const api = createFintrackApi({ fetch: fetchStub })
    await api.createTransaction('acc-1', {
      account_id: 'acc-1',
      status: 'booked',
      amount: '-12.50',
      currency: 'EUR',
      creditor: 'Bakery',
      debtor: '',
      remittance: 'bread',
      bank_code: '',
      external_id: '',
      booking_date: '2026-12-01',
      value_date: '2026-12-01',
      category_id: null,
      project_id: null,
      tax_flag: null,
      manual_fields: [],
      tag_ids: [],
    })
    respond = () => json(204)
    await api.deleteTransaction('tx-1')

    expect(calls[0]?.method).toBe('POST')
    expect(calls[0]?.url).toBe('/api/v1/accounts/acc-1/transactions')
    expect(JSON.parse(calls[0]?.body ?? '{}')).toMatchObject({ amount: '-12.50' })
    expect(calls[1]?.method).toBe('DELETE')
    expect(calls[1]?.url).toBe('/api/v1/transactions/tx-1')
  })

  it('lists, creates and deletes tags', async () => {
    respond = () => json(200, { items: [] })
    const api = createFintrackApi({ fetch: fetchStub })
    await api.listTags()
    respond = () => json(201, { id: 't1', name: 'holiday' })
    await api.createTag('holiday')
    respond = () => json(204)
    await api.deleteTag('t1')

    expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual([
      'GET /api/v1/tags',
      'POST /api/v1/tags',
      'DELETE /api/v1/tags/t1',
    ])
    expect(JSON.parse(calls[1]?.body ?? '{}')).toEqual({ name: 'holiday' })
  })

  it('uploads an import file as multipart form data', async () => {
    respond = () => json(200, { imported: 3, skipped: 1 })
    const api = createFintrackApi({ fetch: fetchStub })
    const result = await api.importFile('conn-1', new Blob(['a;b'], { type: 'text/csv' }))

    expect(result).toEqual({ imported: 3, skipped: 1 })
    expect(calls[0]?.method).toBe('POST')
    expect(calls[0]?.url).toBe('/api/v1/provider-connections/conn-1/import')
  })

  it.each([
    {
      name: 'a 429 with the error shape',
      status: 429,
      body: { error: { code: 'rate_limited', message: 'sync limit reached' } },
      code: 'rate_limited',
    },
    {
      name: 'a 429 without a body',
      status: 429,
      body: undefined,
      code: 'rate_limited',
    },
    {
      name: 'a 413 with the error shape',
      status: 413,
      body: { error: { code: 'payload_too_large', message: 'file too large' } },
      code: 'payload_too_large',
    },
    {
      name: 'a 413 without a body',
      status: 413,
      body: undefined,
      code: 'payload_too_large',
    },
  ])('gives $name the contract code $code', async ({ status, body, code }) => {
    respond = () => json(status, body)
    const api = createFintrackApi({ fetch: fetchStub })
    const failure = await api.syncConnection('conn-1').catch((e) => e)

    expect(failure).toBeInstanceOf(ApiError)
    expect((failure as ApiError).code).toBe(code)
    expect((failure as ApiError).status).toBe(status)
    expect(isRateLimited(failure)).toBe(status === 429)
    expect(isPayloadTooLarge(failure)).toBe(status === 413)
  })

  it('keeps the Retry-After seconds of a 429', async () => {
    respond = () =>
      new Response(JSON.stringify({ error: { code: 'rate_limited', message: 'limit' } }), {
        status: 429,
        headers: { 'Content-Type': 'application/json', 'Retry-After': '120' },
      })
    const api = createFintrackApi({ fetch: fetchStub })
    const failure = await api.syncConnection('conn-1').catch((e) => e)

    expect((failure as ApiError).retryAfter).toBe(120)
  })

  it('keeps a 409 conflict code untouched', async () => {
    respond = () => json(409, { error: { code: 'conflict', message: 'not a manual account' } })
    const api = createFintrackApi({ fetch: fetchStub })
    const failure = await api.deleteTransaction('tx-1').catch((e) => e)

    expect((failure as ApiError).code).toBe(ErrorCode.conflict)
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

  it('answers empty tag and transaction lists', async () => {
    const api = createMockApi()
    await expect(api.listTags()).resolves.toEqual({ items: [] })
    await expect(api.deleteTransaction('tx-1')).rejects.toMatchObject({ status: 404 })
  })

  it('lets a test override one method', async () => {
    const api = createMockApi({ listAccounts: () => Promise.resolve({ items: [] }) })
    await expect(api.listAccounts()).resolves.toEqual({ items: [] })
  })
})
