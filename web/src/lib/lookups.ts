import type { FintrackApi } from '../api/client'
import type { Account, Category, Project, Tag, Transaction } from '../api/types'

/** Lookups are the small lists a transaction row refers to by id. */
export interface Lookups {
  accounts: Account[]
  categories: Category[]
  projects: Project[]
  tags: Tag[]
  /** A list was longer than the 500 rows read, so a name may be missing. */
  cut: boolean
  names: {
    accounts: Map<string, string>
    categories: Map<string, string>
    projects: Map<string, string>
    tags: Map<string, string>
  }
}

/** loadLookups fetches accounts, categories, projects and tags, up to 500 each. */
export async function loadLookups(api: FintrackApi): Promise<Lookups> {
  const [accounts, categories, projects, tags] = await Promise.all([
    api.listAccounts({ limit: 500 }),
    api.listCategories({ limit: 500 }),
    api.listProjects({ limit: 500 }),
    api.listTags({ limit: 500 }),
  ])
  const byName = <T extends { id: string; name: string }>(items: T[]) =>
    new Map(items.map((item) => [item.id, item.name]))
  return {
    accounts: accounts.items,
    categories: categories.items,
    projects: projects.items,
    tags: tags.items,
    cut: [accounts, categories, projects, tags].some((page) => page.next_cursor !== undefined),
    names: {
      accounts: byName(accounts.items),
      categories: byName(categories.items),
      projects: byName(projects.items),
      tags: byName(tags.items),
    },
  }
}

/** counterparty is the other side of a booking: the payee of an expense, the payer of
 *  an income. The sign of the decimal string decides, no number is made of it. */
export function counterparty(transaction: Transaction): string {
  const expense = transaction.amount.startsWith('-')
  const [first, second] = expense
    ? [transaction.creditor, transaction.debtor]
    : [transaction.debtor, transaction.creditor]
  return first || second
}
