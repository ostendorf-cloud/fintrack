// A mock client with invented data, for view tests. It builds on createMockApi, keeps
// transactions and rules in memory and applies the filters the views send. Every value is
// made up: no account number, no real payload.
import { createMockApi, type MockApi } from './mock'
import type { FintrackApi } from './client'
import type {
  Account,
  Balance,
  Category,
  CategorySpending,
  Leftover,
  Project,
  Rule,
  Tag,
  Transaction,
} from './types'

export const fixtureIds = {
  checking: '11111111-0000-4000-8000-000000000001',
  shared: '11111111-0000-4000-8000-000000000002',
  groceries: '22222222-0000-4000-8000-000000000001',
  rent: '22222222-0000-4000-8000-000000000002',
  holiday: '33333333-0000-4000-8000-000000000001',
  garden: '33333333-0000-4000-8000-000000000002',
  tagTrip: '44444444-0000-4000-8000-000000000001',
  tagGift: '44444444-0000-4000-8000-000000000002',
  txMarket: '55555555-0000-4000-8000-000000000001',
  txHotel: '55555555-0000-4000-8000-000000000002',
  txSalary: '55555555-0000-4000-8000-000000000003',
}

export const fixtureAccounts: Account[] = [
  {
    id: fixtureIds.checking,
    connection_id: 'c1',
    name: 'Main account',
    currency: 'EUR',
    kind: 'checking',
    share_percent: '100',
    archived: false,
  },
  {
    id: fixtureIds.shared,
    connection_id: 'c1',
    name: 'Shared account',
    currency: 'EUR',
    kind: 'checking',
    share_percent: '50.00',
    archived: false,
  },
]

export const fixtureBalances: Balance[] = [
  {
    id: 'b1',
    account_id: fixtureIds.checking,
    amount: '1200.50',
    currency: 'EUR',
    as_of: '2026-11-30',
    source: 'provider',
  },
  {
    id: 'b2',
    account_id: fixtureIds.checking,
    amount: '1534.20',
    currency: 'EUR',
    as_of: '2026-12-05',
    source: 'provider',
  },
  {
    id: 'b3',
    account_id: fixtureIds.shared,
    amount: '-80.00',
    currency: 'EUR',
    as_of: '2026-12-05',
    source: 'manual',
  },
]

export const fixtureCategories: Category[] = [
  { id: fixtureIds.groceries, name: 'Groceries', parent_id: null },
  { id: fixtureIds.rent, name: 'Rent', parent_id: null },
]

export const fixtureTags: Tag[] = [
  { id: fixtureIds.tagTrip, name: 'trip' },
  { id: fixtureIds.tagGift, name: 'gift' },
]

export const fixtureProjects: Project[] = [
  {
    id: fixtureIds.holiday,
    name: 'Holiday',
    budget: '1500.00',
    currency: 'EUR',
    total_cost: '1234.50',
    archived: false,
  },
  {
    id: fixtureIds.garden,
    name: 'Garden',
    budget: null,
    currency: 'EUR',
    total_cost: '89.99',
    archived: false,
  },
]

function transaction(overrides: Partial<Transaction> & Pick<Transaction, 'id'>): Transaction {
  return {
    account_id: fixtureIds.checking,
    status: 'booked',
    amount: '-10.00',
    currency: 'EUR',
    creditor: '',
    debtor: '',
    remittance: '',
    bank_code: '',
    external_id: overrides.id,
    booking_date: '2026-12-02',
    value_date: '2026-12-02',
    category_id: null,
    project_id: null,
    tax_flag: null,
    manual_fields: [],
    tag_ids: [],
    source: 'provider',
    ...overrides,
  }
}

export const fixtureTransactions: Transaction[] = [
  transaction({
    id: fixtureIds.txMarket,
    amount: '-42.17',
    creditor: 'Corner Market',
    remittance: 'Card payment groceries',
    booking_date: '2026-12-03',
    category_id: fixtureIds.groceries,
  }),
  transaction({
    id: fixtureIds.txHotel,
    amount: '-640.00',
    creditor: 'Seaside Hotel',
    remittance: 'Booking 4711',
    booking_date: '2026-12-01',
    project_id: fixtureIds.holiday,
    tax_flag: { tax_year: 2026, note: 'business trip' },
    manual_fields: ['project_id', 'tax_flag'],
    tag_ids: [fixtureIds.tagTrip],
  }),
  transaction({
    id: fixtureIds.txSalary,
    amount: '2500.00',
    debtor: 'Example Employer',
    remittance: 'Salary December',
    booking_date: '2026-12-01',
  }),
]

export const fixtureLeftover: Leftover = {
  month: '2026-12',
  currency: 'EUR',
  income: '2500.00',
  fixed_costs: '950.00',
  spent: '412.30',
  leftover: '1137.70',
}

export const fixtureTrend: Leftover[] = [
  { ...fixtureLeftover, month: '2026-10', spent: '700.00', leftover: '850.00' },
  { ...fixtureLeftover, month: '2026-11', spent: '1800.00', leftover: '-250.00' },
  fixtureLeftover,
]

export const fixtureSpending: CategorySpending[] = [
  { category_id: fixtureIds.groceries, amount: '-212.30', currency: 'EUR' },
  { category_id: fixtureIds.rent, amount: '-950.00', currency: 'EUR' },
]

export interface FixtureApi extends MockApi {
  /** The rules the view created through createRule. */
  rules: Rule[]
  /** The transactions as the last patch left them. */
  transactions: Transaction[]
}

/** createFixtureApi returns a signed in mock with the data above. A test replaces single
 *  methods through overrides. */
export function createFixtureApi(overrides: Partial<FintrackApi> = {}): FixtureApi {
  const transactions = fixtureTransactions.map((t) => ({ ...t }))
  const rules: Rule[] = []
  const page = <T>(items: T[]) => Promise.resolve({ items })

  const api = createMockApi(
    {
      listAccounts: () => page(fixtureAccounts),
      listBalances: (id) => page(fixtureBalances.filter((b) => b.account_id === id)),
      listCategories: () => page(fixtureCategories),
      listTags: () => page(fixtureTags),
      listProjects: () => page(fixtureProjects),
      getProject(id) {
        const found = fixtureProjects.find((p) => p.id === id)
        return found
          ? Promise.resolve(found)
          : Promise.reject(new Error(`no fixture project ${id}`))
      },
      listTransactions(filter = {}) {
        const q = filter.q?.toLowerCase()
        return page(
          transactions.filter(
            (t) =>
              (filter.account_id === undefined || t.account_id === filter.account_id) &&
              (filter.category_id === undefined || t.category_id === filter.category_id) &&
              (filter.project_id === undefined || t.project_id === filter.project_id) &&
              (filter.status === undefined || t.status === filter.status) &&
              (filter.tax_flag === undefined || (t.tax_flag !== null) === filter.tax_flag) &&
              (q === undefined ||
                [t.creditor, t.debtor, t.remittance].some((s) => s.toLowerCase().includes(q))),
          ),
        )
      },
      patchTransaction(id, patch) {
        const index = transactions.findIndex((t) => t.id === id)
        const current = transactions[index]
        if (current === undefined) {
          return Promise.reject(new Error(`no fixture transaction ${id}`))
        }
        const next: Transaction = { ...current, ...patch }
        for (const field of ['category_id', 'project_id', 'tax_flag'] as const) {
          if (field in patch) {
            const rest = next.manual_fields.filter((f) => f !== field)
            next.manual_fields = patch[field] === null ? rest : [...rest, field]
          }
        }
        transactions[index] = next
        return Promise.resolve(next)
      },
      patchAccount(id, patch) {
        const found = fixtureAccounts.find((a) => a.id === id)
        return found
          ? Promise.resolve({ ...found, ...patch })
          : Promise.reject(new Error(`no fixture account ${id}`))
      },
      createRule(rule) {
        const created: Rule = { id: `rule-${rules.length + 1}`, ...rule }
        rules.push(created)
        return Promise.resolve(created)
      },
      taxTransactions: (year) => page(transactions.filter((t) => t.tax_flag?.tax_year === year)),
      leftover: () => Promise.resolve(fixtureLeftover),
      trend: () => page(fixtureTrend),
      categorySpending: () => page(fixtureSpending),
      ...overrides,
    },
    { signedIn: true },
  )
  return Object.assign(api, { rules, transactions })
}
