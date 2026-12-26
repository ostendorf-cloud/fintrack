// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import { amountInput, parseEnteredAmount } from './amount'
import { messageKey } from './message-key'
import { barLengths } from './statistics'

type Goal = Schemas['Goal']
type Account = Schemas['Account']

/** Where the saved amount of a goal comes from. */
export type GoalSource = 'account' | 'manual'

/** The fields of the form of a goal, as the person typed them. */
export interface GoalForm {
  name: string
  amount: string
  currency: string
  /** `YYYY-MM-DD`, or empty without a date. */
  due_on: string
  source: GoalSource
  account_id: string
  saved: string
}

export type GoalErrors = Partial<Record<keyof GoalForm, string>>

export function emptyGoal(): GoalForm {
  return { name: '', amount: '', currency: 'EUR', due_on: '', source: 'account', account_id: '', saved: '' }
}

/** The form of a goal that exists. A goal that lost its account asks for one again. */
export function goalForm(locale: string, goal: Goal): GoalForm {
  const manual = goal.account_id === null && goal.saved !== null
  return {
    name: goal.name,
    amount: amountInput(locale, goal.amount),
    currency: goal.currency,
    due_on: goal.due_on ?? '',
    source: manual ? 'manual' : 'account',
    account_id: goal.account_id ?? '',
    saved: manual ? amountInput(locale, goal.saved!) : '',
  }
}

/** The values of a goal for the request, or what is wrong with the form. */
export function goalInput(
  locale: string,
  form: GoalForm,
): { input?: Schemas['GoalUpdate'] & { currency: string }; errors: GoalErrors } {
  const errors: GoalErrors = {}
  const name = form.name.trim()
  const amount = parseEnteredAmount(locale, form.amount)
  const currency = form.currency.trim().toUpperCase()
  const saved = form.source === 'manual' ? parseEnteredAmount(locale, form.saved) : null

  if (!name) errors.name = messageKey('goals.error.name')
  if (!amount || !/[1-9]/.test(amount)) errors.amount = messageKey('goals.error.amount')
  if (!/^[A-Z]{3}$/.test(currency)) errors.currency = messageKey('goals.error.currency')
  if (form.source === 'manual' && saved === null) errors.saved = messageKey('goals.error.saved')
  if (form.source === 'account' && !form.account_id) errors.account_id = messageKey('goals.error.account')
  if (Object.keys(errors).length > 0 || !amount) return { errors }
  return {
    errors,
    input: {
      name,
      amount,
      currency,
      due_on: form.due_on || null,
      account_id: form.source === 'account' ? form.account_id : null,
      saved,
    },
  }
}

/** The accounts that a goal of a space may count: its currency, no loan, and for a household its own. */
export function goalAccounts(
  accounts: Account[],
  spaceId: string,
  household: boolean,
  currency: string,
): Account[] {
  return accounts.filter(
    (account) =>
      account.kind !== 'loan' &&
      account.currency === currency.trim().toUpperCase() &&
      (!household || account.space.id === spaceId),
  )
}

const stateKeys: Record<Schemas['GoalState'], string> = {
  open: messageKey('goals.state.open'),
  reached: messageKey('goals.state.reached'),
  overdue: messageKey('goals.state.overdue'),
  unlinked: messageKey('goals.state.unlinked'),
  unknown: messageKey('goals.state.unknown'),
}

export function goalStateKey(state: Schemas['GoalState']): string {
  return stateKeys[state]
}

/** The length of the bar of what is saved, in percent. It is full from the amount on. */
export function savedLength(goal: Pick<Goal, 'saved' | 'amount'>): number {
  return barLengths([goal.saved ?? '0', goal.amount])[0]!
}

/** The currencies that need an amount per month, sorted. */
export function goalCurrencies(goals: Pick<Goal, 'currency' | 'per_month'>[]): string[] {
  return [...new Set(goals.filter((goal) => goal.per_month !== null).map((goal) => goal.currency))].sort()
}
