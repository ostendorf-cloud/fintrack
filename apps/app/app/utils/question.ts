// SPDX-License-Identifier: Elastic-2.0

// The lists behind the figures of an answer. A link is built from the query that ran, never from
// text of the model.

import type { Schemas } from '@cashflut/api-client'
import { messageKey } from './message-key'

export type ConversationQuery = Schemas['ConversationQuery']
export type ConversationQuestion = Schemas['ConversationQuestion']

export interface Link {
  path: string
  query: Record<string, string | string[]>
}

/** How long a question may be. */
export const maxQuestion = 1000

/** While a question runs, the page reads again this often, beside the live events. */
export const questionRefresh = 15_000

export const isRunning = (questions: { state: string }[]) =>
  questions.some((item) => item.state === 'running')

/**
 * The transactions behind a sum of the chosen or of the compared months: those of the categories of a
 * row, without a row those the query was limited to. A row without a category is Unsorted.
 */
export function sumLink(
  query: ConversationQuery,
  currency: string,
  figure: string,
  row: { category_ids: string[] } | null,
  compared = false,
): Link {
  const ids = row ? row.category_ids : query.category_ids
  return {
    path: '/statistics/transactions',
    query: {
      view: query.view,
      currency,
      figure,
      from: compared ? query.compare_from : query.from,
      to: compared ? query.compare_to : query.to,
      ...(ids.length > 0 ? { category_id: ids } : {}),
      ...(row && ids.length === 0 ? { unsorted: 'true' } : {}),
      ...(query.space_id ? { space_id: query.space_id } : {}),
    },
  }
}

/** The transactions a search looked at. */
export function searchLink(query: ConversationQuery): Link {
  return {
    path: '/transactions',
    query: {
      q: query.text,
      ...(query.from ? { from: query.from } : {}),
      ...(query.to ? { to: query.to } : {}),
      ...(query.space_id ? { space_id: query.space_id } : {}),
    },
  }
}

const byFailure: Record<string, string> = {
  budget_spent: messageKey('questions.failed.budgetSpent'),
  model_failed: messageKey('questions.failed.modelFailed'),
  no_answer: messageKey('questions.failed.noAnswer'),
  switched_off: messageKey('questions.failed.switchedOff'),
  interrupted: messageKey('questions.failed.interrupted'),
}

/** The message key of the reason why a question failed. */
export function failureKey(code: string | null): string {
  return (code && byFailure[code]) || messageKey('questions.failed.interrupted')
}
