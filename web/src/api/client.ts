// The typed client of /api/v1. govue's createClient does the transport: the session cookie,
// the X-CSRF-Token header on every unsafe method and the mapping of the error shape to
// ApiError. This module adds the paths and the types, and keeps the CSRF token that
// GET /me hands out.
import { createClient } from '@ostendorf-cloud/govue'

import type {
  Account,
  AccountPatch,
  Balance,
  Category,
  CategorySpending,
  Leftover,
  ListQuery,
  Me,
  Page,
  Project,
  ProjectCreate,
  ProjectPatch,
  ProviderConnection,
  Rule,
  Subscription,
  Transaction,
  TransactionFilter,
  TransactionPatch,
} from './types'

export interface FintrackApi {
  login(email: string, password: string): Promise<void>
  logout(): Promise<void>
  /** me reads the signed in user and remembers the CSRF token of the session. */
  me(): Promise<Me>

  listConnections(query?: ListQuery): Promise<Page<ProviderConnection>>
  syncConnection(id: string): Promise<ProviderConnection>

  listAccounts(query?: ListQuery): Promise<Page<Account>>
  getAccount(id: string): Promise<Account>
  patchAccount(id: string, patch: AccountPatch): Promise<Account>
  listBalances(id: string, range?: { from?: string; to?: string }): Promise<Page<Balance>>

  listTransactions(filter?: TransactionFilter): Promise<Page<Transaction>>
  getTransaction(id: string): Promise<Transaction>
  patchTransaction(id: string, patch: TransactionPatch): Promise<Transaction>

  listCategories(query?: ListQuery): Promise<Page<Category>>
  listProjects(query?: ListQuery): Promise<Page<Project>>
  createProject(project: ProjectCreate): Promise<Project>
  patchProject(id: string, patch: ProjectPatch): Promise<Project>
  deleteProject(id: string): Promise<void>

  listRules(query?: ListQuery): Promise<Page<Rule>>
  taxTransactions(year: number, query?: ListQuery): Promise<Page<Transaction>>

  leftover(month: string): Promise<Leftover>
  trend(from: string, to: string): Promise<Page<Leftover>>
  categorySpending(from: string, to: string): Promise<Page<CategorySpending>>
  subscriptions(): Promise<Page<Subscription>>
}

export interface ApiOptions {
  /** Called once when the server says the session is gone. */
  onUnauthenticated?: () => void
  /** Replaced in tests. */
  fetch?: typeof globalThis.fetch
}

export function createFintrackApi(options: ApiOptions = {}): FintrackApi {
  let csrf: string | undefined
  const http = createClient({
    csrfToken: () => csrf,
    onUnauthenticated: options.onUnauthenticated,
    fetch: options.fetch,
  })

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

    listAccounts: (query) => http.get('/accounts', { query }),
    getAccount: (id) => http.get(`/accounts/${enc(id)}`),
    patchAccount: (id, patch) => http.patch(`/accounts/${enc(id)}`, patch),
    listBalances: (id, range) => http.get(`/accounts/${enc(id)}/balances`, { query: range }),

    listTransactions: (filter) => http.get('/transactions', { query: filter }),
    getTransaction: (id) => http.get(`/transactions/${enc(id)}`),
    patchTransaction: (id, patch) => http.patch(`/transactions/${enc(id)}`, patch),

    listCategories: (query) => http.get('/categories', { query }),
    listProjects: (query) => http.get('/projects', { query }),
    createProject: (project) => http.post('/projects', project),
    patchProject: (id, patch) => http.patch(`/projects/${enc(id)}`, patch),
    deleteProject: (id) => http.del(`/projects/${enc(id)}`),

    listRules: (query) => http.get('/rules', { query }),
    taxTransactions: (year, query) => http.get(`/tax/${year}`, { query }),

    leftover: (month) => http.get('/stats/leftover', { query: { month } }),
    trend: (from, to) => http.get('/stats/trend', { query: { from, to } }),
    categorySpending: (from, to) => http.get('/stats/categories', { query: { from, to } }),
    subscriptions: () => http.get('/stats/subscriptions'),
  }
}

function enc(id: string): string {
  return encodeURIComponent(id)
}
