// SPDX-License-Identifier: Elastic-2.0

import type { Category, Transaction } from '@fintrack/api-client'

type Translate = (key: string) => string

/** The message key of the name of a category of the starting set. */
export function categoryNameKey(key: string): string {
  return `categoryName.${key.replace('.', '_')}`
}

/**
 * The name a person gave the category, else the translated name of its key. No category is
 * Unsorted. In a household, transfers are the ones between the accounts of the household.
 */
export function categoryLabel(t: Translate, category: Category | undefined, householdId?: string): string {
  if (category?.name) return category.name
  if (!category?.key) return t('category.unsorted')
  if (category.key === 'transfers' && category.space_id === householdId) {
    return t('categoryName.transfers_household')
  }
  return t(categoryNameKey(category.key))
}

/** Transfers and contributions have no subcategory and are not deleted. */
export function isFixed(category: Category): boolean {
  return category.key === 'transfers' || category.key === 'contributions'
}

export interface CategoryNode {
  category: Category
  children: Category[]
}

/** The main categories with their subcategories, in the order of the list. */
export function categoryTree(categories: Category[]): CategoryNode[] {
  return categories
    .filter((category) => category.parent_id === null)
    .map((category) => ({
      category,
      children: categories.filter((child) => child.parent_id === category.id),
    }))
}

/** The options of a select in two levels. A subcategory also names its main category. */
export function categoryOptions(
  categories: Category[],
  label: (category: Category) => string,
): { value: string; label: string }[] {
  return categoryTree(categories).flatMap(({ category, children }) => [
    { value: category.id, label: label(category) },
    ...children.map((child) => ({ value: child.id, label: `${label(category)} › ${label(child)}` })),
  ])
}

export interface RuleDraft {
  counterparty_iban?: string
  counterparty?: string
  purpose?: string
}

/** The first condition of a rule made from a transaction: the IBAN, else the name, else the purpose. */
export function draftRule(transaction: Transaction): RuleDraft {
  if (transaction.counterparty_iban) return { counterparty_iban: transaction.counterparty_iban }
  if (transaction.counterparty_name) return { counterparty: transaction.counterparty_name.slice(0, 200) }
  return { purpose: transaction.purpose.slice(0, 200) }
}
