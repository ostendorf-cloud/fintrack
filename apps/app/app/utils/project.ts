// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import { amountInput, parseEnteredAmount } from './amount'
import { messageKey } from './message-key'
import { barLengths } from './statistics'

type Project = Schemas['Project']
type SelectionResult = Schemas['ProjectSelectionResult']

/** The most transactions that one request adds or takes out. */
export const selectionLimit = 100

/** What a save of several transactions stored in one project. */
export interface SelectionReport {
  action: 'add' | 'remove'
  /** The name of the project. */
  project: string
  result: SelectionResult
}

/** The fields of the form of a project, as the person typed them. */
export interface ProjectForm {
  name: string
  /** `YYYY-MM-DD`, or empty without one. */
  starts_on: string
  ends_on: string
  /** Empty without a budget. */
  amount: string
  currency: string
}

export type ProjectErrors = Partial<Record<keyof ProjectForm, string>>

export function emptyProject(): ProjectForm {
  return { name: '', starts_on: '', ends_on: '', amount: '', currency: 'EUR' }
}

export function projectForm(locale: string, project: Project): ProjectForm {
  return {
    name: project.name,
    starts_on: project.starts_on ?? '',
    ends_on: project.ends_on ?? '',
    amount: project.budget ? amountInput(locale, project.budget.amount) : '',
    currency: project.budget?.currency ?? 'EUR',
  }
}

/** The values of a project for the request, or what is wrong with the form. */
export function projectInput(
  locale: string,
  form: ProjectForm,
): { input?: Schemas['ProjectUpdate']; errors: ProjectErrors } {
  const errors: ProjectErrors = {}
  const name = form.name.trim()
  const budgeted = form.amount.trim() !== ''
  const amount = budgeted ? parseEnteredAmount(locale, form.amount) : null
  const currency = form.currency.trim().toUpperCase()

  if (!name) errors.name = messageKey('projects.error.name')
  if (budgeted && (!amount || !/[1-9]/.test(amount))) errors.amount = messageKey('projects.error.amount')
  if (budgeted && !/^[A-Z]{3}$/.test(currency)) errors.currency = messageKey('projects.error.currency')
  if (form.starts_on && form.ends_on && form.ends_on < form.starts_on) {
    errors.ends_on = messageKey('projects.error.period')
  }
  if (Object.keys(errors).length > 0) return { errors }
  return {
    errors,
    input: {
      name,
      starts_on: form.starts_on || null,
      ends_on: form.ends_on || null,
      budget: amount ? { amount, currency } : null,
    },
  }
}

/** The length of the bar of what is spent of the budget, in percent. It is full from the budget on. */
export function budgetLength(project: Pick<Project, 'budget' | 'spent'>): number {
  const { budget, spent } = project
  if (!budget) return 0
  const used = spent.find((item) => item.currency === budget.currency)?.amount ?? '0'
  return Math.min(barLengths([used, budget.amount])[0]!, 100)
}

/** The projects a transaction of a space can be put into: the open ones, and the one it is in. */
export function projectChoices(projects: Project[], spaceId: string, current: string): Project[] {
  return projects.filter(
    (project) => project.space_id === spaceId && (project.closed_at === null || project.id === current),
  )
}

/** The project of a space among those that hold a transaction, or empty. */
export function projectOfSpace(projects: Project[], ids: string[], spaceId: string): string {
  return projects.find((project) => project.space_id === spaceId && ids.includes(project.id))?.id ?? ''
}

/** A list in parts that one request each takes. */
export function parts<T>(items: T[], size = selectionLimit): T[][] {
  return Array.from({ length: Math.ceil(items.length / size) }, (_, i) =>
    items.slice(i * size, (i + 1) * size),
  )
}

/** The results of the parts of one selection as one. */
export function sumResults(results: SelectionResult[]): SelectionResult {
  const skipped = new Map<Schemas['ProjectSkipReason'], number>()
  for (const result of results) {
    for (const { reason, count } of result.skipped) skipped.set(reason, (skipped.get(reason) ?? 0) + count)
  }
  return {
    changed: results.reduce((sum, result) => sum + result.changed, 0),
    moved: results.reduce((sum, result) => sum + result.moved, 0),
    skipped: [...skipped].map(([reason, count]) => ({ reason, count })),
  }
}

const skipKeys: Record<Schemas['ProjectSkipReason'], string> = {
  not_visible: messageKey('projects.skipped.notVisible'),
  not_household: messageKey('projects.skipped.notHousehold'),
  already_in_project: messageKey('projects.skipped.alreadyInProject'),
  other_project_closed: messageKey('projects.skipped.otherProjectClosed'),
  not_in_project: messageKey('projects.skipped.notInProject'),
}

export function skipReasonKey(reason: Schemas['ProjectSkipReason']): string {
  return skipKeys[reason]
}
