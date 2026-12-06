// The wire types of docs/api.md. Amounts and percentages are decimal strings, dates are
// YYYY-MM-DD, timestamps are RFC 3339 in UTC. No amount is ever a number here.

export interface Me {
  id: string
  email: string
  csrf_token: string
}

export interface Page<T> {
  items: T[]
  next_cursor?: string
}

// Query shapes are type aliases, not interfaces: only an alias is assignable to the
// index signature of the transport's query option.
export type ListQuery = {
  limit?: number
  cursor?: string
}

export type ConnectionKind =
  'mock' | 'manual' | 'balance_only' | 'file_import' | 'enablebanking' | 'paypal'

export type ConnectionStatus = 'pending' | 'active' | 'expiring' | 'expired' | 'error'

export interface ProviderConnection {
  id: string
  kind: ConnectionKind
  name: string
  status: ConnectionStatus
  consent_expires_at: string | null
  last_synced_at: string | null
}

export type AccountKind =
  'checking' | 'savings' | 'card' | 'depot' | 'wallet' | 'prepaid' | 'cash' | 'other'

/** The result of an import: rows written and rows skipped as duplicates or invalid. */
export interface ImportResult {
  imported: number
  skipped: number
}

export interface Account {
  id: string
  connection_id: string
  name: string
  currency: string
  kind: AccountKind
  share_percent: string
  archived: boolean
}

export interface AccountPatch {
  name?: string
  share_percent?: string
  archived?: boolean
}

export interface Balance {
  id: string
  account_id: string
  amount: string
  currency: string
  as_of: string
  source: 'provider' | 'manual'
}

export interface TaxFlag {
  tax_year: number
  note: string
}

export type TransactionSource = 'provider' | 'manual'

export type TransactionStatus = 'booked' | 'pending'

/** The fields a user set by a patch. A rule never overwrites them. */
export type ManualField = 'category_id' | 'project_id' | 'tax_flag'

export interface Transaction {
  id: string
  account_id: string
  status: TransactionStatus
  amount: string
  currency: string
  creditor: string
  debtor: string
  remittance: string
  bank_code: string
  external_id: string
  booking_date: string
  value_date: string
  category_id: string | null
  project_id: string | null
  tax_flag: TaxFlag | null
  manual_fields: ManualField[]
  tag_ids: string[]
  source: TransactionSource
}

/** The body of POST /accounts/{id}/transactions: a transaction without id and source. */
export type TransactionCreate = Omit<Transaction, 'id' | 'source'>

export interface Tag {
  id: string
  name: string
}

export type TransactionFilter = ListQuery & {
  account_id?: string
  category_id?: string
  project_id?: string
  tag_id?: string
  status?: TransactionStatus
  from?: string
  to?: string
  min_amount?: string
  max_amount?: string
  tax_flag?: boolean
  q?: string
}

/**
 * A patch sets only the fields it names. null clears a field and removes it from
 * manual_fields. The last group is accepted for a manual transaction only.
 */
export interface TransactionPatch {
  category_id?: string | null
  project_id?: string | null
  tax_flag?: TaxFlag | null
  tag_ids?: string[]
  amount?: string
  currency?: string
  creditor?: string
  debtor?: string
  remittance?: string
  status?: TransactionStatus
  booking_date?: string
  value_date?: string
}

export interface Category {
  id: string
  name: string
  parent_id: string | null
}

export interface Project {
  id: string
  name: string
  budget: string | null
  currency: string
  total_cost: string
  archived: boolean
}

export interface ProjectCreate {
  name: string
  budget?: string | null
  currency: string
}

export interface ProjectPatch {
  name?: string
  budget?: string | null
  archived?: boolean
}

export interface RuleMatch {
  creditor?: string
  debtor?: string
  remittance_contains?: string
  min_amount?: string
  max_amount?: string
}

export interface Rule {
  id: string
  match: RuleMatch
  category_id: string | null
  project_id: string | null
  tax_flag: TaxFlag | null
  priority: number
}

/** The body of POST /rules: a rule without id. */
export type RuleCreate = Omit<Rule, 'id'>

export interface Leftover {
  month: string
  currency: string
  income: string
  fixed_costs: string
  spent: string
  leftover: string
}

export interface CategorySpending {
  category_id: string
  amount: string
  currency: string
}

export interface Subscription {
  creditor: string
  amount: string
  currency: string
  interval: 'monthly' | 'quarterly' | 'yearly'
  last_booking_date: string
}
