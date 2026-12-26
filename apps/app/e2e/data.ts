// SPDX-License-Identifier: Elastic-2.0

// Invented demo data for the mock API. No person, bank or number here is real.
import type { Schemas } from '../../../packages/api-client/src/index.ts'

export const id = (n: number) => `01970000-0000-7000-8000-${String(n).padStart(12, '0')}`

export const alex: Schemas['Person'] = { user_id: id(1), name: 'Alex', email: 'alex@example.com' }
export const sam: Schemas['Person'] = { user_id: id(2), name: 'Sam', email: 'sam@example.com' }

export const personalSpace = { id: id(10), kind: 'personal', name: 'Personal' } as const
export const householdSpace = { id: id(11), kind: 'household', name: 'Home' } as const
// A household has the id of its space.
export const householdId = id(11)

export interface State {
  household: Schemas['Household'] | null
  invitations: Schemas['Invitation'][]
  received: Schemas['ReceivedInvitation'][]
  accounts: Schemas['Account'][]
  transactions: Schemas['Transaction'][]
  pending: Schemas['PendingTransaction'][]
  applications: Schemas['BankApplication'][]
  connections: Schemas['BankConnection'][]
  imports: (Schemas['Import'] & { account_id: string })[]
  categories: Schemas['Category'][]
  budgets: Schemas['Budget'][]
  goals: Schemas['Goal'][]
  /** Without what they cost: the mock adds that up from the transactions. */
  projects: Schemas['Project'][]
  rules: Schemas['CategoryRule'][]
  contracts: Schemas['Contract'][]
  suggestions: Schemas['ContractSuggestion'][]
  rejections: (Schemas['ContractRejection'] & { suggestion: Schemas['ContractSuggestion'] })[]
  ai: Schemas['AiStatus']
  conversations: Schemas['ConversationDetail'][]
}

type Seeded = [n: number, key: string, kind: Schemas['CategoryKind'], parent?: number]

// A part of the starting set, the same in both spaces.
const starting: Seeded[] = [
  [1, 'income', 'income'],
  [2, 'living', 'spending'],
  [3, 'living.groceries', 'spending', 2],
  [4, 'mobility', 'spending'],
  [5, 'health', 'spending'],
  [6, 'transfers', 'transfer'],
]

/** The id of a category of the starting set in a space. */
export const categoryId = (space: string, n: number) => id((space === personalSpace.id ? 200 : 300) + n)

function categoriesOf(space: string): Schemas['Category'][] {
  return starting.map(([n, key, kind, parent]) => ({
    id: categoryId(space, n),
    space_id: space,
    parent_id: parent ? categoryId(space, parent) : null,
    key,
    name: null,
    kind,
  }))
}

function project(
  input: Pick<Schemas['Project'], 'id' | 'name'> & Partial<Schemas['Project']>,
): Schemas['Project'] {
  return {
    space_id: personalSpace.id,
    starts_on: null,
    ends_on: null,
    budget: null,
    budget_left: null,
    closed_at: null,
    transactions: 0,
    spent: [],
    ...input,
  }
}

function contract(
  input: Pick<Schemas['Contract'], 'id' | 'name' | 'amount' | 'next_due_on'> & Partial<Schemas['Contract']>,
): Schemas['Contract'] {
  return {
    space_id: personalSpace.id,
    account_id: id(101),
    my_amount: input.amount,
    currency: 'EUR',
    interval: 'monthly',
    notice_count: null,
    notice_unit: null,
    ends_on: null,
    renewal_months: null,
    price_note: '',
    saving: false,
    counterparty_name: input.name,
    counterparty_iban: '',
    last_charge_on: null,
    cancel_by: null,
    ended: false,
    ...input,
  }
}

function suggestion(
  input: Pick<Schemas['ContractSuggestion'], 'id' | 'name' | 'amount'> &
    Partial<Schemas['ContractSuggestion']>,
  now: number,
): Schemas['ContractSuggestion'] {
  return {
    space_id: personalSpace.id,
    account_id: id(101),
    counterparty_name: input.name,
    counterparty_iban: '',
    currency: 'EUR',
    interval: 'monthly',
    charges: 3,
    last_charge_on: day(now, -10),
    next_due_on: day(now, 20),
    unconfirmed: false,
    saving: false,
    ...input,
  }
}

const days = (now: number, n: number) => new Date(now + n * 86_400_000).toISOString()
const day = (now: number, n: number) => days(now, n).slice(0, 10)

function account(
  now: number,
  input: Pick<Schemas['Account'], 'id' | 'name' | 'kind'> & Partial<Schemas['Account']>,
  amount: string,
): Schemas['Account'] {
  return {
    currency: 'EUR',
    iban: 'DE00123456780000000000',
    space: personalSpace,
    managed_by: alex,
    shares: [],
    my_share_percent: '100',
    unassigned_percent: '0',
    balance: { amount, as_of: day(now, 0) },
    my_balance: amount,
    connected: true,
    connection_state: 'active',
    synced_at: days(now, 0),
    ...input,
  }
}

const parties = [
  ['Corner Bakery', 'Bread and rolls', '-8.40'],
  ['Green Grocer', 'Weekly shopping', '-62.15'],
  ['City Utilities', 'Electricity, contract 4711', '-84.00'],
  ['Example Employer', 'Salary', '2850.00'],
  ['Bike Workshop', 'Brake pads', '-37.90'],
  ['Public Library', 'Annual fee', '-20.00'],
] as const

// A budget of this month with its figures, one for each state the page shows.
function budget(
  now: number,
  values: Pick<Schemas['Budget'], 'id' | 'space_id' | 'category_id'> & Partial<Schemas['Budget']>,
): Schemas['Budget'] {
  const month = day(now, 0).slice(0, 7)
  return {
    category_ids: [values.category_id],
    period: 'monthly',
    currency: 'EUR',
    amount: '300.00',
    carry_over: false,
    carried: '0.00',
    available: '300.00',
    spent: '120.00',
    left: '180.00',
    expected: '250.00',
    state: 'ok',
    from: month,
    to: month,
    ...values,
  }
}

// A goal with its figures: by hand unless an account is named.
function goal(
  values: Pick<Schemas['Goal'], 'id' | 'space_id' | 'name'> & Partial<Schemas['Goal']>,
): Schemas['Goal'] {
  return {
    amount: '1500.00',
    currency: 'EUR',
    due_on: null,
    account_id: null,
    saved: '600.00',
    missing: '900.00',
    per_month: null,
    state: 'open',
    ...values,
  }
}

export function seed(now: number): State {
  const accounts = [
    account(now, { id: id(101), name: 'Everyday account', kind: 'current' }, '2431.18'),
    account(
      now,
      {
        id: id(102),
        name: 'Holiday savings',
        kind: 'savings',
        connected: false,
        connection_state: null,
        synced_at: null,
      },
      '8200.00',
    ),
    account(
      now,
      {
        id: id(103),
        name: 'Joint account',
        kind: 'current',
        space: householdSpace,
        shares: [
          { user_id: alex.user_id, name: 'Alex', email: alex.email, percent: '50.00' },
          { user_id: sam.user_id, name: 'Sam', email: sam.email, percent: '30.00' },
        ],
        my_share_percent: '50.00',
        unassigned_percent: '20.00',
        my_balance: '1728.39',
      },
      '3456.78',
    ),
    account(
      now,
      {
        id: id(104),
        name: 'Shared card',
        kind: 'card',
        iban: null,
        space: householdSpace,
        managed_by: sam,
        shares: [
          { user_id: alex.user_id, name: 'Alex', email: alex.email, percent: '50.00' },
          { user_id: sam.user_id, name: 'Sam', email: sam.email, percent: '50.00' },
        ],
        my_share_percent: '50.00',
        my_balance: '-60.20',
        connected: false,
        connection_state: null,
        synced_at: null,
      },
      '-120.40',
    ),
  ]
  const transactions = Array.from({ length: 60 }, (_, n): Schemas['Transaction'] => {
    const [name, purpose, amount] = parties[n % parties.length]!
    const target = accounts[n % 2 === 0 ? 0 : 2]!
    return {
      id: id(1000 + n),
      account_id: target.id,
      account_name: target.name,
      space_id: target.space.id,
      booking_date: day(now, -n),
      value_date: day(now, -n),
      amount,
      currency: 'EUR',
      counterparty_name: name,
      counterparty_iban: '',
      purpose,
      bank_code: '',
      merchant_category_code: '',
      source: 'bank',
      suggestion: null,
      project_ids: n === 1 ? [id(800)] : [],
      // The grocer is sorted by a rule, the bike shop by hand, the rest is not sorted.
      ...(name === 'Green Grocer'
        ? { category_id: categoryId(target.space.id, 3), category_source: 'rule' as const }
        : name === 'Bike Workshop'
          ? { category_id: categoryId(target.space.id, 4), category_source: 'manual' as const }
          : { category_id: null, category_source: null }),
    }
  })
  const pending = [
    [accounts[0]!, 'Night Cinema', 'Two tickets', '-24.00'],
    [accounts[2]!, 'Corner Kiosk', 'Newspaper', '-3.20'],
  ] as const
  return {
    pending: pending.map(([target, name, purpose, amount], n) => ({
      id: id(2000 + n),
      account_id: target.id,
      account_name: target.name,
      space_id: target.space.id,
      date: day(now, 0),
      amount,
      currency: 'EUR',
      counterparty_name: name,
      counterparty_iban: '',
      purpose,
    })),
    categories: [...categoriesOf(personalSpace.id), ...categoriesOf(householdSpace.id)],
    budgets: [
      budget(now, {
        id: id(600),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 3),
        category_ids: [categoryId(personalSpace.id, 3), categoryId(householdSpace.id, 3)],
        carry_over: true,
        carried: '20.00',
        available: '320.00',
        left: '200.00',
      }),
      budget(now, {
        id: id(601),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 4),
        amount: '100.00',
        available: '100.00',
        spent: '80.00',
        left: '20.00',
        expected: '130.00',
        state: 'tight',
      }),
      budget(now, {
        id: id(602),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 5),
        period: 'yearly',
        amount: '50.00',
        available: '50.00',
        spent: '62.50',
        left: '-12.50',
        expected: null,
        state: 'over',
        from: `${day(now, 0).slice(0, 4)}-01`,
      }),
      budget(now, {
        id: id(603),
        space_id: householdSpace.id,
        category_id: categoryId(householdSpace.id, 2),
        amount: '900.00',
        available: '900.00',
        spent: '410.00',
        left: '490.00',
        expected: '860.00',
      }),
    ],
    projects: [
      project({ id: id(800), name: 'Summer trip', budget: { amount: '500.00', currency: 'EUR' } }),
      project({ id: id(801), name: 'Kitchen', space_id: householdSpace.id }),
      project({ id: id(802), name: 'Old move', closed_at: new Date(now).toISOString() }),
    ],
    goals: [
      goal({
        id: id(700),
        space_id: personalSpace.id,
        name: 'Summer holiday',
        due_on: day(now, 190),
        per_month: '150.00',
      }),
      goal({
        id: id(701),
        space_id: personalSpace.id,
        name: 'Emergency fund',
        amount: '5000.00',
        account_id: id(102),
        saved: '5200.00',
        missing: '0.00',
        state: 'reached',
      }),
      goal({
        id: id(702),
        space_id: personalSpace.id,
        name: 'New bike',
        saved: null,
        missing: null,
        state: 'unlinked',
      }),
      goal({
        id: id(703),
        space_id: householdSpace.id,
        name: 'New roof',
        amount: '12000.00',
        saved: '2000.00',
        missing: '10000.00',
        due_on: day(now, 400),
        per_month: '800.00',
      }),
    ],
    rules: [
      {
        id: id(70),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 3),
        priority: 100,
        counterparty: 'Green Grocer',
        counterparty_iban: null,
        purpose: null,
        amount_min: '5.0000',
        amount_max: null,
        merchant_category_code: null,
      },
    ],
    household: { id: householdId, name: 'Home', members: [alex, sam] },
    invitations: [
      {
        id: id(30),
        email: 'kim@example.com',
        state: 'open',
        invited_by_name: 'Alex',
        expires_at: days(now, 12),
      },
      {
        id: id(31),
        email: 'sam@example.com',
        state: 'accepted',
        invited_by_name: 'Alex',
        expires_at: days(now, -3),
      },
    ],
    received: [],
    imports: [],
    contracts: [
      contract({
        id: id(400),
        name: 'Phone plan',
        amount: '12.99',
        next_due_on: day(now, 0),
        ends_on: day(now, 200),
        renewal_months: 12,
        notice_count: 1,
        notice_unit: 'month',
        cancel_by: day(now, 170),
      }),
      contract({
        id: id(401),
        name: 'Home internet',
        amount: '40.00',
        my_amount: '20.00',
        next_due_on: day(now, 45),
        space_id: householdSpace.id,
        account_id: id(103),
      }),
      contract({
        id: id(402),
        name: 'Old gym',
        amount: '30.00',
        next_due_on: day(now, -40),
        ends_on: day(now, -50),
        ended: true,
      }),
    ],
    suggestions: [
      suggestion({ id: id(500), name: 'Streaming Box', amount: '9.99' }, now),
      suggestion(
        {
          id: id(501),
          name: 'Bike Insurance',
          amount: '99.00',
          interval: 'yearly',
          charges: 2,
          unconfirmed: true,
        },
        now,
      ),
    ],
    rejections: [],
    conversations: [],
    ai: {
      available: true,
      model: 'example-model',
      tokens_used: 50_000,
      daily_tokens: 200_000,
      spaces: [
        { space_id: personalSpace.id, enabled: false },
        { space_id: householdSpace.id, enabled: false },
      ],
    },
    accounts,
    transactions,
    applications: [
      {
        id: id(40),
        provider: 'enablebanking',
        application_id: '00000000-aaaa-4bbb-8ccc-000000000000',
        created_at: days(now, -30),
      },
    ],
    connections: [
      {
        id: id(50),
        bank_name: 'Demo Bank',
        bank_country: 'DE',
        state: 'active',
        consent_expires_at: days(now, 80),
        last_synced_at: days(now, 0),
        last_run: { state: 'succeeded', error_code: null, inserted: 3, finished_at: days(now, 0) },
        next_sync_possible_at: null,
        next_scheduled_sync_at: days(now, 0.25),
      },
      {
        id: id(51),
        bank_name: 'Sample Savings Bank',
        bank_country: 'DE',
        state: 'expired',
        consent_expires_at: days(now, -2),
        last_synced_at: days(now, -3),
        last_run: { state: 'failed', error_code: 'consent_expired', inserted: 0, finished_at: days(now, -2) },
        next_sync_possible_at: null,
        next_scheduled_sync_at: null,
      },
    ],
  }
}

const cents = (value: number) => (value / 100).toFixed(2)

function monthBefore(month: string, n: number): string {
  const [year = 0, number = 1] = month.split('-').map(Number)
  return new Date(Date.UTC(year, number - 1 - n, 1)).toISOString().slice(0, 7)
}

type Entry = [space: number[], cents: number]

function categorySums(view: 'person' | 'household', [ids, spent]: Entry): Schemas['StatisticsSubcategory'] {
  const spaces = view === 'person' ? [personalSpace.id, householdSpace.id] : [householdSpace.id]
  return {
    category_ids: ids.flatMap((n) => spaces.map((space) => categoryId(space, n))),
    spent: cents(spent),
    previous_month: cents(Math.round(spent * 0.9)),
    same_month_last_year: cents(Math.round(spent * 1.1)),
    average: cents(Math.round(spent * 0.95)),
  }
}

/** Invented figures of a month and the 12 before it. The household has a part of those of a person. */
export function statisticsOf(view: 'person' | 'household', month: string): Schemas['Statistics'] {
  const part = view === 'person' ? 1 : 0.6
  const scaled = (value: number) => Math.round(value * part)
  const months = Array.from({ length: 13 }, (_, n) => {
    const back = 12 - n
    const income = scaled(285_000 + ((back * 7) % 5) * 4_000)
    const spending = scaled(190_000 + ((back * 11) % 7) * 9_000)
    return {
      month: monthBefore(month, back),
      income: cents(income),
      spending: cents(spending),
      remaining: cents(income - spending),
      saved: cents(scaled(30_000)),
      savings_rate: (((income - spending) * 100) / income).toFixed(1),
    }
  })
  const living = categorySums(view, [[2], scaled(62_400)])
  return {
    view,
    month,
    currencies: [
      {
        currency: 'EUR',
        months,
        average_months: 12,
        categories: [
          { ...living, subcategories: [categorySums(view, [[3], scaled(48_215)])] },
          { ...categorySums(view, [[4], scaled(21_730)]), subcategories: [] },
          { ...categorySums(view, [[5], scaled(6_200)]), subcategories: [] },
          { ...categorySums(view, [[], scaled(3_150)]), previous_month: null, subcategories: [] },
        ],
        counterparties: [
          { name: 'Green Grocer', spent: cents(scaled(31_075)) },
          { name: 'City Utilities', spent: cents(scaled(8_400)) },
          { name: 'Corner Bakery', spent: cents(scaled(4_200)) },
        ],
        balances: Array.from({ length: 13 }, (_, n) => ({
          month: monthBefore(month, 12 - n),
          amount: cents(scaled(640_000 + n * 21_000 + ((n * 5) % 3) * 30_000)),
          computed: n < 5,
          accounts_missing: n < 2 ? 1 : 0,
        })),
      },
    ],
  }
}

const liquid = ['current', 'savings', 'cash', 'card']

/**
 * The forecast of the accounts as they are now. The usual figures are invented: the balance grows by
 * the same amount each month, and the range widens with it.
 */
export function forecastOf(
  view: 'person' | 'household',
  today: string,
  accounts: Schemas['Account'][],
  goals: Schemas['Goal'][],
): Schemas['Forecast'] {
  const seen = accounts.filter(
    (entry) => liquid.includes(entry.kind) && (view === 'person' || entry.space.kind === 'household'),
  )
  const space = view === 'person' ? personalSpace.id : householdSpace.id
  const currencies = [...new Set(seen.map((entry) => entry.currency))].sort()
  return {
    view,
    today,
    currencies: currencies.map((currency) => {
      const own = seen.filter((entry) => entry.currency === currency)
      const balances = own.map((entry) =>
        view === 'person' ? entry.my_balance : (entry.balance?.amount ?? null),
      )
      const known = balances.filter((value): value is string => value !== null)
      const balance = known.reduce((total, value) => total + Math.round(Number(value) * 100), 0)
      const need = goals
        .filter((entry) => entry.space_id === space && entry.currency === currency)
        .reduce((total, entry) => total + Math.round(Number(entry.per_month ?? 0) * 100), 0)
      const left = view === 'person' ? 52_000 : 40_000
      return {
        currency,
        balance: known.length ? cents(balance) : null,
        accounts_missing: balances.length - known.length,
        full_months: 12,
        usual: {
          income: '2850.00',
          spending: '1880.00',
          saved: '200.00',
          moved: '-100.00',
          contracts: '450.00',
        },
        months: Array.from({ length: 13 }, (_, n) => {
          const amount = balance + n * 32_000
          const range = Math.round(Math.sqrt(n + 0.5) * 15_000)
          return {
            month: monthBefore(today.slice(0, 7), -n),
            amount: cents(amount),
            low: cents(amount - range),
            high: cents(amount + range),
            contracts: n % 3 === 0 ? '690.00' : '450.00',
          }
        }),
        left_per_month: cents(left),
        goals_per_month: need ? cents(need) : null,
        goals_state: need ? (need <= left ? 'enough' : 'short') : null,
      }
    }),
  }
}

/**
 * The net worth of the accounts as they are now. The months before the chosen one are invented: each
 * is a step below the one after it, and the first two leave one account out.
 */
export function netWorthOf(
  view: 'person' | 'household',
  month: string,
  accounts: Schemas['Account'][],
): Schemas['NetWorth'] {
  const seen = accounts.filter((entry) => view === 'person' || entry.space.kind === 'household')
  const counted = seen.map((entry) => {
    const balance = view === 'person' ? entry.my_balance : (entry.balance?.amount ?? null)
    const value = balance === null ? null : Math.round(Number(balance) * 100)
    return { entry, value: value === null ? null : entry.kind === 'loan' ? -Math.abs(value) : value }
  })
  const currencies = [...new Set(seen.map((entry) => entry.currency))].sort()
  return {
    view,
    month,
    currencies: currencies.map((currency) => {
      const own = counted.filter((item) => item.entry.currency === currency)
      const sum = (keep: (value: number) => boolean) =>
        own.reduce((total, item) => total + (item.value !== null && keep(item.value) ? item.value : 0), 0)
      const assets = sum((value) => value > 0)
      const debts = sum((value) => value < 0)
      return {
        currency,
        months: Array.from({ length: 13 }, (_, n) => {
          const step = (12 - n) * 10_000
          return {
            month: monthBefore(month, 12 - n),
            amount: cents(assets + debts - step),
            assets: cents(assets - step),
            debts: cents(debts),
            computed: n < 5,
            accounts_missing: n < 2 ? 1 : 0,
          }
        }),
        accounts: own.map(({ entry, value }) => ({
          id: entry.id,
          name: entry.name,
          kind: entry.kind,
          amount: value === null ? null : cents(value),
          computed: false,
        })),
      }
    }),
  }
}

/** The answer to any question: groceries of two months with the figures a server filled in. */
export function answeredQuestion(n: number, question: string): Schemas['ConversationQuestion'] {
  const month = new Date().toISOString().slice(0, 7)
  const groceries = [categoryId(personalSpace.id, 3)]
  const figure = (amount: string) => ({ amount, compared: null, difference: null, change_percent: null })
  return {
    id: id(n),
    question,
    state: 'answered',
    error_code: null,
    created_at: new Date().toISOString(),
    answer: [
      { kind: 'text', value: 'You spent ' },
      { kind: 'amount', value: '412.30', currency: 'EUR' },
      { kind: 'text', value: ' on ' },
      { kind: 'category', value: 'Groceries', category_ids: groceries },
      { kind: 'text', value: ' in ' },
      { kind: 'month', value: month },
      { kind: 'text', value: '.' },
    ],
    queries: [
      {
        tool: 'category_sums',
        view: 'person',
        from: month,
        to: month,
        compare_from: '',
        compare_to: '',
        category_ids: groceries,
        text: '',
        space_id: null,
        truncated: false,
        totals: [],
        categories: [
          { currency: 'EUR', side: 'spending', is_main: false, category_ids: groceries, ...figure('412.30') },
        ],
        contracts: [],
        contract_totals: [],
        transactions: [],
        search_totals: [],
      },
    ],
  }
}
