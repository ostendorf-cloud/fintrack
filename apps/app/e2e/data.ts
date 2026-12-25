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
