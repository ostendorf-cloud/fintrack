// SPDX-License-Identifier: Elastic-2.0

import type { Account, Contract, ContractSuggestion, Schemas } from '@cashflut/api-client'
import { amountInput, parseEnteredAmount } from './amount'
import { normalizeIban } from './entry'
import { messageKey } from './message-key'

/** The fields of the form of a contract, as the person typed them. */
export interface ContractForm {
  account_id: string
  name: string
  amount: string
  /** The currency of what the form was filled from. It counts while the account stays. */
  currency: string
  currency_account: string
  interval: Schemas['ContractInterval']
  next_due_on: string
  counterparty_name: string
  counterparty_iban: string
  notice_count: string
  notice_unit: Schemas['NoticeUnit']
  ends_on: string
  renews: boolean
  renewal_months: string
  price_note: string
  saving: boolean
}

export type ContractErrors = Partial<Record<keyof ContractForm, string>>

export function emptyContract(): ContractForm {
  return {
    account_id: '',
    name: '',
    amount: '',
    currency: '',
    currency_account: '',
    interval: 'monthly',
    next_due_on: '',
    counterparty_name: '',
    counterparty_iban: '',
    notice_count: '',
    notice_unit: 'month',
    ends_on: '',
    renews: false,
    renewal_months: '12',
    price_note: '',
    saving: false,
  }
}

/** The form of a contract that exists. Saving it unchanged changes nothing. */
export function contractForm(locale: string, contract: Contract): ContractForm {
  return {
    account_id: contract.account_id,
    name: contract.name,
    amount: amountInput(locale, contract.amount),
    currency: contract.currency,
    currency_account: contract.account_id,
    interval: contract.interval,
    next_due_on: contract.next_due_on,
    counterparty_name: contract.counterparty_name,
    counterparty_iban: contract.counterparty_iban,
    notice_count: contract.notice_count ? String(contract.notice_count) : '',
    notice_unit: contract.notice_unit ?? 'month',
    ends_on: contract.ends_on ?? '',
    renews: contract.renewal_months !== null,
    renewal_months: String(contract.renewal_months ?? 12),
    price_note: contract.price_note,
    saving: contract.saving,
  }
}

/** The form that confirms a suggestion. */
export function suggestionForm(locale: string, suggestion: ContractSuggestion): ContractForm {
  return {
    ...emptyContract(),
    account_id: suggestion.account_id,
    name: [...suggestion.name].slice(0, 100).join(''),
    amount: amountInput(locale, suggestion.amount),
    currency: suggestion.currency,
    currency_account: suggestion.account_id,
    interval: suggestion.interval,
    next_due_on: suggestion.next_due_on,
    counterparty_name: suggestion.counterparty_name,
    counterparty_iban: suggestion.counterparty_iban,
    saving: suggestion.saving,
  }
}

const isDay = (value: string) =>
  /^\d{4}-\d{2}-\d{2}$/.test(value) && value >= '1900-01-01' && value <= '2200-12-31'

// The API takes a next due date of at most 10 years ago.
function isTooOld(value: string): boolean {
  const now = new Date().toISOString()
  return value < `${Number(now.slice(0, 4)) - 10}${now.slice(4, 10)}`
}

// A whole number from 1 to max, or null.
function count(value: string, max: number): number | null {
  const text = value.trim()
  const n = Number(text)
  return /^\d+$/.test(text) && n >= 1 && n <= max ? n : null
}

/** The request of a contract, or what is wrong with the form. */
export function contractInput(
  locale: string,
  form: ContractForm,
  accounts: Pick<Account, 'id' | 'currency'>[],
): { input?: Schemas['ContractInput']; errors: ContractErrors } {
  const errors: ContractErrors = {}
  const account = accounts.find((entry) => entry.id === form.account_id)
  const name = form.name.trim()
  const amount = parseEnteredAmount(locale, form.amount)
  const iban = normalizeIban(form.counterparty_iban)
  const noticed = form.notice_count.trim() !== ''
  const notice = noticed ? count(form.notice_count, 365) : null
  const months = form.renews ? count(form.renewal_months, 120) : null

  if (!account) errors.account_id = messageKey('contracts.error.account')
  if (!name) errors.name = messageKey('form.required')
  if (!amount || !/[1-9]/.test(amount)) errors.amount = messageKey('contracts.error.amount')
  if (!isDay(form.next_due_on)) errors.next_due_on = messageKey('contracts.error.date')
  else if (isTooOld(form.next_due_on)) errors.next_due_on = messageKey('contracts.error.dueTooOld')
  if (!/^[A-Z0-9]{0,34}$/.test(iban)) errors.counterparty_iban = messageKey('contracts.error.iban')
  if (noticed && notice === null) errors.notice_count = messageKey('contracts.error.notice')
  if (form.ends_on && !isDay(form.ends_on)) errors.ends_on = messageKey('contracts.error.date')
  if (form.renews && !form.ends_on) errors.ends_on = messageKey('contracts.error.endNeeded')
  if (form.renews && months === null) errors.renewal_months = messageKey('contracts.error.renewal')
  if (Object.keys(errors).length > 0 || !account || !amount) return { errors }
  return {
    errors,
    input: {
      account_id: account.id,
      name,
      amount,
      currency: account.id === form.currency_account ? form.currency : account.currency,
      interval: form.interval,
      next_due_on: form.next_due_on,
      notice_count: notice,
      notice_unit: notice === null ? null : form.notice_unit,
      ends_on: form.ends_on || null,
      renewal_months: months,
      price_note: form.price_note.trim(),
      saving: form.saving,
      counterparty_name: form.counterparty_name.trim(),
      counterparty_iban: iban,
    },
  }
}
