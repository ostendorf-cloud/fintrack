// SPDX-License-Identifier: Elastic-2.0

import createClient, { type Middleware } from 'openapi-fetch'
import type { components, paths } from './schema'

export type { components, paths }
export type Schemas = components['schemas']
export type Problem = Schemas['Problem']
export type ErrorCode = Problem['code']
export type Me = Schemas['Me']
export type Household = Schemas['Household']
export type Person = Schemas['Person']
export type HouseholdRef = Schemas['HouseholdRef']
export type Invitation = Schemas['Invitation']
export type InvitationState = Schemas['InvitationState']
export type ReceivedInvitation = Schemas['ReceivedInvitation']
export type BankApplication = Schemas['BankApplication']
export type BankApplicationList = Schemas['BankApplicationList']
export type Bank = Schemas['Bank']
export type BankConnection = Schemas['BankConnection']
export type ConnectionState = Schemas['ConnectionState']
export type SyncRun = Schemas['SyncRun']
export type Account = Schemas['Account']
export type AccountKind = Schemas['AccountKind']
export type SpaceKind = Schemas['SpaceKind']
export type Share = Schemas['Share']
export type ShareInput = Schemas['ShareInput']
export type Transaction = Schemas['Transaction']
export type PendingTransaction = Schemas['PendingTransaction']
export type Language = Schemas['Language']
export type PushSubscriptionInput = Schemas['PushSubscriptionInput']
export type TransactionSource = Schemas['TransactionSource']
export type AccountCreateInput = Schemas['AccountCreateInput']
export type BalanceInput = Schemas['BalanceInput']
export type TransactionInput = Schemas['TransactionInput']
export type CsvMapping = Schemas['CsvMapping']
export type ImportPreview = Schemas['ImportPreview']
export type ImportRow = Schemas['ImportRow']
export type ImportDoubt = Schemas['ImportDoubt']
export type Import = Schemas['Import']
export type ImportResult = Schemas['ImportResult']
export type ImportFormat = Schemas['ImportFormat']
export type Category = Schemas['Category']
export type CategoryKind = Schemas['CategoryKind']
export type CategorySource = Schemas['CategorySource']
export type CategoryRule = Schemas['CategoryRule']
export type CategoryRuleInput = Schemas['CategoryRuleInput']
export type CategoryRulePreview = Schemas['CategoryRulePreview']
export type Contract = Schemas['Contract']
export type ContractSuggestion = Schemas['ContractSuggestion']
export type ContractRejection = Schemas['ContractRejection']
export type ContractSummary = Schemas['ContractSummary']
export type Conversation = Schemas['Conversation']
export type ConversationDetail = Schemas['ConversationDetail']
export type ConversationQuestion = Schemas['ConversationQuestion']
export type ConversationQuery = Schemas['ConversationQuery']
export type AnswerPart = Schemas['AnswerPart']
export type QuestionError = Schemas['QuestionError']

// The values of the enums of the contract. `satisfies` fails the type check when one is wrong.
export const accountKinds = [
  'current',
  'savings',
  'card',
  'loan',
  'cash',
  'depot',
  'other',
] as const satisfies readonly AccountKind[]
export const connectionStates = [
  'pending',
  'active',
  'expired',
  'revoked',
] as const satisfies readonly ConnectionState[]
export const invitationStates = [
  'open',
  'accepted',
  'declined',
  'withdrawn',
  'expired',
] as const satisfies readonly InvitationState[]

export const categoryKinds = [
  'income',
  'spending',
  'saving',
  'transfer',
  'contribution',
] as const satisfies readonly CategoryKind[]
export const categorySources = ['manual', 'rule', 'transfer'] as const satisfies readonly CategorySource[]

/** Error thrown for every answer that is not successful. Carries the status and, when the API sent one, the problem. */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem | null

  /** The stable name of the error, or null when the API sent no problem. */
  get code(): ErrorCode | null {
    return this.problem?.code ?? null
  }

  constructor(status: number, message: string, problem: Problem | null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }
}

function isProblem(value: unknown): value is Problem {
  if (typeof value !== 'object' || value === null) return false
  const v = value as Record<string, unknown>
  return typeof v.title === 'string' && typeof v.status === 'number'
}

/** Maps a failed response body to a typed error. A body that is no problem keeps only the status. */
export function toApiError(status: number, body: unknown): ApiError {
  if (isProblem(body)) return new ApiError(status, body.title, body)
  return new ApiError(status, `Request failed with status ${status}`, null)
}

function trimSlashes(value: string): string {
  let end = value.length
  while (end > 0 && value[end - 1] === '/') end -= 1
  return value.slice(0, end)
}

export interface ClientOptions {
  /** Replaces the global `fetch`, for tests. */
  fetch?: typeof fetch
  /** Called for an answer that says the session is missing. */
  onUnauthenticated?: () => void
}

/**
 * Builds the API client. `apiUrl` is the origin of the API from the runtime settings, empty for
 * the origin of the page. The paths of the contract start with `/v1`. Requests carry the session
 * cookie, also when the API has another origin. The client throws an `ApiError` for every answer
 * that is not successful.
 */
export function createApiClient(apiUrl: string, options: ClientOptions = {}) {
  const client = createClient<paths>({
    baseUrl: trimSlashes(apiUrl),
    credentials: 'include',
    ...(options.fetch ? { fetch: options.fetch } : {}),
  })
  const throwOnProblem: Middleware = {
    async onResponse({ response }) {
      if (response.ok) return undefined
      if (response.status === 401) options.onUnauthenticated?.()
      let body: unknown = null
      try {
        body = await response.clone().json()
      } catch {
        body = null
      }
      throw toApiError(response.status, body)
    },
  }
  client.use(throwOnProblem)
  return client
}

export type ApiClient = ReturnType<typeof createApiClient>
