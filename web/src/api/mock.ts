// An in-memory FintrackApi for tests. It signs in with one fixed operator, answers empty
// lists and refuses everything else with the error shape the backend uses. A test replaces
// single methods through `overrides`.
import { ApiError, ErrorCode } from '@ostendorf-cloud/govue'

import type { FintrackApi } from './client'
import type { Me } from './types'

export const mockOperator = {
  email: 'operator@example.org',
  password: 'correct horse battery staple',
}

export interface MockApi extends FintrackApi {
  /** signedIn is true between a successful login and a logout. */
  signedIn: boolean
}

function unauthenticated(): ApiError {
  return new ApiError({
    code: ErrorCode.unauthenticated,
    message: 'no valid session',
    status: 401,
  })
}

function notFound(): ApiError {
  return new ApiError({ code: ErrorCode.notFound, message: 'no such row', status: 404 })
}

export function createMockApi(
  overrides: Partial<FintrackApi> = {},
  options: { signedIn?: boolean } = {},
): MockApi {
  const me: Me = {
    id: '6f1c2d8e-3b4a-4c5d-8e9f-0a1b2c3d4e5f',
    email: mockOperator.email,
    csrf_token: 'csrf-token-0001',
  }
  const empty = () => Promise.resolve({ items: [] })
  const api: MockApi = {
    signedIn: options.signedIn ?? false,
    login(email, password) {
      if (email !== mockOperator.email || password !== mockOperator.password) {
        return Promise.reject(unauthenticated())
      }
      api.signedIn = true
      return Promise.resolve()
    },
    logout() {
      api.signedIn = false
      return Promise.resolve()
    },
    me() {
      return api.signedIn ? Promise.resolve(me) : Promise.reject(unauthenticated())
    },
    listConnections: empty,
    syncConnection: () => Promise.reject(notFound()),
    listAccounts: empty,
    getAccount: () => Promise.reject(notFound()),
    patchAccount: () => Promise.reject(notFound()),
    listBalances: empty,
    listTransactions: empty,
    getTransaction: () => Promise.reject(notFound()),
    patchTransaction: () => Promise.reject(notFound()),
    listCategories: empty,
    listProjects: empty,
    createProject: () =>
      Promise.reject(
        new ApiError({ code: 'not_implemented', message: 'not implemented', status: 501 }),
      ),
    patchProject: () => Promise.reject(notFound()),
    deleteProject: () => Promise.reject(notFound()),
    listRules: empty,
    taxTransactions: empty,
    leftover: () => Promise.reject(notFound()),
    trend: empty,
    categorySpending: empty,
    subscriptions: empty,
  }
  return Object.assign(api, overrides)
}
