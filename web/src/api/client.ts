// The typed client of /api/v1. govue's createClient does the transport: the session cookie,
// the X-CSRF-Token header on every unsafe method and the mapping of the error shape to
// ApiError. This module adds the paths and the types, and keeps the CSRF token that
// GET /me hands out.
import { ApiError, createClient, isApiError } from '@ostendorf-cloud/govue'

import type {
  Account,
  AccountPatch,
  Balance,
  Category,
  CategorySpending,
  ImportResult,
  Leftover,
  ListQuery,
  Me,
  Page,
  Project,
  ProjectCreate,
  ProjectPatch,
  ProviderConnection,
  Rule,
  RuleCreate,
  Subscription,
  Tag,
  Transaction,
  TransactionCreate,
  TransactionFilter,
  TransactionPatch,
} from './types'

/** Where the versioned API lives. govue's client uses the same default. */
const API_BASE = '/api/v1'

export interface FintrackApi {
  login(email: string, password: string): Promise<void>
  logout(): Promise<void>
  /** me reads the signed in user and remembers the CSRF token of the session. */
  me(): Promise<Me>

  listConnections(query?: ListQuery): Promise<Page<ProviderConnection>>
  /** A fifth sync in 24 hours answers 429 rate_limited, see isRateLimited. */
  syncConnection(id: string): Promise<ProviderConnection>
  /** Only a connection of kind file_import takes a file, any other answers 409. */
  importFile(id: string, file: File | Blob): Promise<ImportResult>

  listAccounts(query?: ListQuery): Promise<Page<Account>>
  getAccount(id: string): Promise<Account>
  patchAccount(id: string, patch: AccountPatch): Promise<Account>
  listBalances(
    id: string,
    range?: { from?: string; to?: string } & ListQuery,
  ): Promise<Page<Balance>>

  listTransactions(filter?: TransactionFilter): Promise<Page<Transaction>>
  getTransaction(id: string): Promise<Transaction>
  patchTransaction(id: string, patch: TransactionPatch): Promise<Transaction>
  /** Needs an account of a manual or balance_only connection, any other answers 409. */
  createTransaction(accountId: string, transaction: TransactionCreate): Promise<Transaction>
  /** Removes a manual transaction. A provider transaction answers 409. */
  deleteTransaction(id: string): Promise<void>

  listCategories(query?: ListQuery): Promise<Page<Category>>
  listTags(query?: ListQuery): Promise<Page<Tag>>
  createTag(name: string): Promise<Tag>
  deleteTag(id: string): Promise<void>
  listProjects(query?: ListQuery): Promise<Page<Project>>
  getProject(id: string): Promise<Project>
  createProject(project: ProjectCreate): Promise<Project>
  patchProject(id: string, patch: ProjectPatch): Promise<Project>
  deleteProject(id: string): Promise<void>

  listRules(query?: ListQuery): Promise<Page<Rule>>
  createRule(rule: RuleCreate): Promise<Rule>
  taxTransactions(year: number, query?: ListQuery): Promise<Page<Transaction>>
  /**
   * The URL of the CSV export of a tax year. The export is text/csv, not JSON, so the
   * browser downloads it through a link. A GET needs the session cookie and no CSRF token.
   */
  taxExportUrl(year: number): string

  leftover(month: string): Promise<Leftover>
  trend(from: string, to: string): Promise<Page<Leftover>>
  categorySpending(from: string, to: string): Promise<Page<CategorySpending>>
  subscriptions(): Promise<Page<Subscription>>
}

/** The codes docs/api.md adds to the shared set. */
export const apiCode = {
  payloadTooLarge: 'payload_too_large',
  rateLimited: 'rate_limited',
} as const

/** A limit is reached. retryAfter names the seconds to wait, when the server sent them. */
export function isRateLimited(error: unknown): error is ApiError {
  return isApiError(error) && error.code === apiCode.rateLimited
}

/** The body or an import file exceeds its limit. */
export function isPayloadTooLarge(error: unknown): error is ApiError {
  return isApiError(error) && error.code === apiCode.payloadTooLarge
}

/**
 * contractError pins 413 and 429 to the contract codes. govue names them
 * request_too_large and too_many_requests when the body is missing or not the error
 * shape, the backend names them payload_too_large and rate_limited. One code for a caller.
 */
function contractError(error: unknown): unknown {
  if (!isApiError(error)) {
    return error
  }
  const code =
    error.status === 413
      ? apiCode.payloadTooLarge
      : error.status === 429
        ? apiCode.rateLimited
        : undefined
  if (code === undefined || error.code === code) {
    return error
  }
  return new ApiError({
    code,
    message: error.message,
    status: error.status,
    requestId: error.requestId,
    retryAfter: error.retryAfter,
    details: error.details,
    cause: error,
  })
}

export interface ApiOptions {
  /** Called once when the server says the session is gone. */
  onUnauthenticated?: () => void
  /** Replaced in tests. */
  fetch?: typeof globalThis.fetch
}

export function createFintrackApi(options: ApiOptions = {}): FintrackApi {
  let csrf: string | undefined
  const transport = createClient({
    csrfToken: () => csrf,
    onUnauthenticated: options.onUnauthenticated,
    fetch: options.fetch,
  })
  const guarded = <T>(request: Promise<T>): Promise<T> =>
    request.catch((error: unknown) => {
      throw contractError(error)
    })
  const http = {
    get: <T>(path: string, o?: Parameters<typeof transport.get>[1]) =>
      guarded(transport.get<T>(path, o)),
    post: <T>(path: string, body?: unknown, o?: Parameters<typeof transport.post>[2]) =>
      guarded(transport.post<T>(path, body, o)),
    patch: <T>(path: string, body?: unknown) => guarded(transport.patch<T>(path, body)),
    del: <T>(path: string) => guarded(transport.del<T>(path)),
    upload: <T>(path: string, body: FormData) => guarded(transport.upload<T>(path, body)),
  }

  return {
    async login(email, password) {
      // A wrong login answers 401 as its own result, not as a lost session.
      await http.post<void>('/auth/login', { email, password }, { skipUnauthenticatedHook: true })
    },
    async logout() {
      await http.post<void>('/auth/logout')
      csrf = undefined
    },
    async me() {
      // The caller handles a 401 here: it means "not signed in", not "session lost".
      const me = await http.get<Me>('/me', { cache: 'no-store', skipUnauthenticatedHook: true })
      csrf = me.csrf_token
      return me
    },

    listConnections: (query) => http.get('/provider-connections', { query }),
    syncConnection: (id) => http.post(`/provider-connections/${enc(id)}/sync`),
    importFile(id, file) {
      const form = new FormData()
      form.append('file', file)
      return http.upload(`/provider-connections/${enc(id)}/import`, form)
    },

    listAccounts: (query) => http.get('/accounts', { query }),
    getAccount: (id) => http.get(`/accounts/${enc(id)}`),
    patchAccount: (id, patch) => http.patch(`/accounts/${enc(id)}`, patch),
    listBalances: (id, range) => http.get(`/accounts/${enc(id)}/balances`, { query: range }),

    listTransactions: (filter) => http.get('/transactions', { query: filter }),
    getTransaction: (id) => http.get(`/transactions/${enc(id)}`),
    patchTransaction: (id, patch) => http.patch(`/transactions/${enc(id)}`, patch),
    createTransaction: (accountId, transaction) =>
      http.post(`/accounts/${enc(accountId)}/transactions`, transaction),
    deleteTransaction: (id) => http.del(`/transactions/${enc(id)}`),

    listCategories: (query) => http.get('/categories', { query }),
    listTags: (query) => http.get('/tags', { query }),
    createTag: (name) => http.post('/tags', { name }),
    deleteTag: (id) => http.del(`/tags/${enc(id)}`),
    listProjects: (query) => http.get('/projects', { query }),
    getProject: (id) => http.get(`/projects/${enc(id)}`),
    createProject: (project) => http.post('/projects', project),
    patchProject: (id, patch) => http.patch(`/projects/${enc(id)}`, patch),
    deleteProject: (id) => http.del(`/projects/${enc(id)}`),

    listRules: (query) => http.get('/rules', { query }),
    createRule: (rule) => http.post('/rules', rule),
    taxTransactions: (year, query) => http.get(`/tax/${year}`, { query }),
    taxExportUrl: (year) => `${API_BASE}/tax/${year}/export`,

    leftover: (month) => http.get('/stats/leftover', { query: { month } }),
    trend: (from, to) => http.get('/stats/trend', { query: { from, to } }),
    categorySpending: (from, to) => http.get('/stats/categories', { query: { from, to } }),
    subscriptions: () => http.get('/stats/subscriptions'),
  }
}

function enc(id: string): string {
  return encodeURIComponent(id)
}
