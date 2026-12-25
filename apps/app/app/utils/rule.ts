// SPDX-License-Identifier: Elastic-2.0

import type { CategoryRuleInput } from '@cashflut/api-client'
import { messageKey } from './message-key'

/** The fields of the form of a rule, as the person typed them. */
export interface RuleForm {
  category_id: string
  priority: string
  counterparty: string
  counterparty_iban: string
  purpose: string
  amount_min: string
  amount_max: string
  merchant_category_code: string
}

export const emptyRule: RuleForm = {
  category_id: '',
  priority: '100',
  counterparty: '',
  counterparty_iban: '',
  purpose: '',
  amount_min: '',
  amount_max: '',
  merchant_category_code: '',
}

export type RuleErrors = Partial<Record<keyof RuleForm | 'conditions', string>>

const amount = /^\d{1,15}(\.\d{1,4})?$/

// An amount in ten thousandths, so that two of them compare without a float.
function scaled(value: string): bigint {
  const [whole = '0', fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(4, '0'))
}

/** The request of a rule, or what is wrong with the form. A comma is read as a decimal point. */
export function ruleInput(form: RuleForm): { input?: CategoryRuleInput; errors: RuleErrors } {
  const errors: RuleErrors = {}
  const text = (value: string) => value.trim() || null
  const counterparty = text(form.counterparty)
  const counterpartyIban = text(form.counterparty_iban.replaceAll(' ', '').toUpperCase())
  const purpose = text(form.purpose)
  const min = text(form.amount_min.replace(',', '.'))
  const max = text(form.amount_max.replace(',', '.'))
  const code = text(form.merchant_category_code)

  if (!form.category_id) errors.category_id = messageKey('rule.error.category')
  const priority = Number(form.priority.trim())
  if (!/^\d+$/.test(form.priority.trim()) || priority < 1 || priority > 1000) {
    errors.priority = messageKey('rule.error.priority')
  }
  if (counterpartyIban && !/^[A-Z0-9]{1,34}$/.test(counterpartyIban)) {
    errors.counterparty_iban = messageKey('rule.error.iban')
  }
  if (min && !amount.test(min)) errors.amount_min = messageKey('rule.error.amount')
  if (max && !amount.test(max)) errors.amount_max = messageKey('rule.error.amount')
  if (min && max && !errors.amount_min && !errors.amount_max && scaled(min) > scaled(max)) {
    errors.amount_max = messageKey('rule.error.range')
  }
  if (code && !/^\d{4}$/.test(code)) errors.merchant_category_code = messageKey('rule.error.code')
  if (![counterparty, counterpartyIban, purpose, min, max, code].some(Boolean)) {
    errors.conditions = messageKey('rule.error.conditions')
  }
  if (Object.keys(errors).length > 0) return { errors }
  return {
    errors,
    input: {
      category_id: form.category_id,
      priority,
      counterparty,
      counterparty_iban: counterpartyIban,
      purpose,
      amount_min: min,
      amount_max: max,
      merchant_category_code: code,
    },
  }
}
