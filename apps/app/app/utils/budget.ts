// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import { amountInput, parseEnteredAmount } from './amount'
import { messageKey } from './message-key'
import { barLengths, figureFilter, type FigureFilter, type StatisticsChoice } from './statistics'

export const periods = ['monthly', 'yearly'] as const

type Budget = Schemas['Budget']

/** The fields of the form of a budget, as the person typed them. */
export interface BudgetForm {
  category_id: string
  period: Schemas['BudgetPeriod']
  amount: string
  currency: string
  carry_over: boolean
}

export type BudgetErrors = Partial<Record<keyof BudgetForm, string>>

export function emptyBudget(): BudgetForm {
  return { category_id: '', period: 'monthly', amount: '', currency: 'EUR', carry_over: false }
}

/** The form of a budget that exists. Saving it unchanged changes nothing. */
export function budgetForm(locale: string, budget: Budget): BudgetForm {
  return {
    category_id: budget.category_id,
    period: budget.period,
    amount: amountInput(locale, budget.amount),
    currency: budget.currency,
    carry_over: budget.carry_over,
  }
}

/** The request of a budget, or what is wrong with the form. A yearly budget carries nothing over. */
export function budgetInput(
  locale: string,
  form: BudgetForm,
): { input?: Schemas['BudgetInput']; errors: BudgetErrors } {
  const errors: BudgetErrors = {}
  const amount = parseEnteredAmount(locale, form.amount)
  const currency = form.currency.trim().toUpperCase()

  if (!form.category_id) errors.category_id = messageKey('budgets.error.category')
  if (!amount || !/[1-9]/.test(amount)) errors.amount = messageKey('budgets.error.amount')
  if (!/^[A-Z]{3}$/.test(currency)) errors.currency = messageKey('budgets.error.currency')
  if (Object.keys(errors).length > 0 || !amount) return { errors }
  return {
    errors,
    input: {
      category_id: form.category_id,
      period: form.period,
      amount,
      currency,
      carry_over: form.period === 'monthly' && form.carry_over,
    },
  }
}

const stateKeys: Record<Schemas['BudgetState'], string> = {
  ok: messageKey('budgets.state.ok'),
  tight: messageKey('budgets.state.tight'),
  over: messageKey('budgets.state.over'),
}

export function budgetStateKey(state: Schemas['BudgetState']): string {
  return stateKeys[state]
}

/** The view and the list behind what is spent. */
export function budgetSpending(
  budget: Budget,
  householdId: string | undefined,
): { choice: StatisticsChoice; filter: FigureFilter } {
  return {
    choice: {
      view: budget.space_id === householdId ? 'household' : 'person',
      month: budget.to,
      currency: budget.currency,
      compare: 'previous',
    },
    filter: figureFilter('spending', budget.from, { to: budget.to, category_id: budget.category_ids }),
  }
}

/** The length of the bar of what is spent, in percent. It is full from the available amount on. */
export function spentLength(budget: Pick<Budget, 'spent' | 'available'>): number {
  return barLengths([budget.spent, budget.available])[0]!
}

/** An amount without its sign, for a text that says the direction itself. */
export function withoutSign(amount: string): string {
  return amount.replace(/^-/, '')
}

/** True for an amount that is not zero. */
export function isSomething(amount: string): boolean {
  return /[1-9]/.test(amount)
}
