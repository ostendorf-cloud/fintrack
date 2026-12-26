// SPDX-License-Identifier: Elastic-2.0

// A small stand-in for the Cashflut API, for the browser tests. It answers the calls of the web app
// and keeps the changes in memory. It is not a server.
// `POST /__mock/<action>` changes the data: reset, empty, no-household, invitation, limit, ending,
// fail, new-transaction, suggest, no-model,
// ask-on, no-sentence, limited and failed. `GET /__mock/sent` returns the body of the last writing request.
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import type { Schemas } from '../../../packages/api-client/src/index.ts'
import {
  alex,
  answeredQuestion,
  categoryId,
  householdSpace,
  id,
  netWorthOf,
  forecastOf,
  personalSpace,
  seed,
  statisticsOf,
  type State,
} from './data.ts'

const port = Number(process.env.E2E_API_PORT ?? 0)
const appOrigin = process.env.E2E_APP_ORIGIN ?? ''
const self = `http://127.0.0.1:${port}`
const cookie = 'mock_session'

let state: State = seed(Date.now())
let counter = 5000
let sent: unknown = null
/** While set, the next syncs answer that the limit is reached. */
let limited: string | null = null
/** While true, the list of accounts fails. */
let failing = false
/** While true, the forecast has too little history. */
let short = false
let answers: 'sentence' | 'no-sentence' | 'limited' | 'failed' = 'sentence'
const streams = new Set<ServerResponse>()

function publish() {
  for (const stream of streams) stream.write('event: accounts\ndata: {}\n\n')
}

function send(response: ServerResponse, status: number, body?: unknown) {
  if (body === undefined) {
    response.writeHead(status).end()
    return
  }
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  response.writeHead(status, { 'Content-Type': type }).end(JSON.stringify(body))
}

const problem = (response: ServerResponse, status: number, code: string, extra: object = {}) =>
  send(response, status, { title: code, status, code, ...extra })

async function read(request: IncomingMessage): Promise<Record<string, unknown>> {
  let text = ''
  for await (const chunk of request) text += chunk
  // An upload is a multipart body: each of its fields is kept as the text it was sent as.
  if (request.headers['content-type']?.startsWith('multipart/form-data')) {
    const fields = text.matchAll(
      /name="(\w+)"(?:; filename="[^"]*")?\r\n(?:[^\r\n]+\r\n)*\r\n([\s\S]*?)\r\n--/g,
    )
    return Object.fromEntries([...fields].map((match) => [match[1], match[2]]))
  }
  return text ? (JSON.parse(text) as Record<string, unknown>) : {}
}

const today = () => new Date().toISOString().slice(0, 10)

/** The preview of a CSV file: the date format is left for the person to choose. */
function previewOf(body: Record<string, unknown>) {
  const chosen = JSON.parse(String(body.mapping ?? '{}')) as Record<string, string>
  const complete = !!chosen.date_format
  const row = (number: number, name: string, amount: string) => ({
    row: number,
    booking_date: today(),
    value_date: null,
    amount,
    currency: 'EUR',
    counterparty_name: name,
    counterparty_iban: '',
    purpose: '',
  })
  return {
    format: 'csv',
    columns: ['Day', 'Payee', 'Amount'],
    mapping: {
      header_line: 1,
      delimiter: ';',
      decimal_separator: ',',
      booking_date: 'Day',
      counterparty_name: 'Payee',
      amount: 'Amount',
      ...chosen,
    },
    mapping_complete: complete,
    counts: complete
      ? { new: 2, known: 0, doubtful: 1, unreadable: 1 }
      : { new: 0, known: 0, doubtful: 0, unreadable: 0 },
    sample: complete ? [row(2, 'Book Shop', '-12.50'), row(3, 'Tea House', '-4.00')] : [],
    doubtful: complete
      ? [
          {
            row: row(4, 'BAKERY CORNER', '-8.40'),
            stored: {
              id: id(1000),
              booking_date: today(),
              amount: '-8.40',
              currency: 'EUR',
              counterparty_name: 'Corner Bakery',
              purpose: 'Bread and rolls',
              source: 'bank',
            },
          },
        ]
      : [],
    unreadable: complete ? [{ line: 5, field: 'amount' }] : [],
    digest: 'digest-1',
  }
}

const page = <T>(items: T[]) => ({ items, next_cursor: null })

function me() {
  const household = state.household && { id: state.household.id, name: state.household.name }
  return {
    id: alex.user_id,
    email: alex.email,
    name: alex.name,
    personal_space_id: personalSpace.id,
    household,
  }
}

/** A rough sum: the real rules are tested in the server. */
function summaryOf(scope: string) {
  const counted = state.contracts.filter(
    (entry) => !entry.ended && (scope === 'person' || entry.space_id === householdSpace.id),
  )
  const amount = (entry: Schemas['Contract']) => (scope === 'person' ? entry.my_amount : entry.amount)
  const year = counted.reduce((sum, entry) => {
    const times = { monthly: 12, quarterly: 4, yearly: 1 }[entry.interval]
    return sum + Math.round(Number(amount(entry)) * 100) * times
  }, 0)
  const end = new Date()
  const until = new Date(Date.UTC(end.getUTCFullYear(), end.getUTCMonth() + 1, 0)).toISOString().slice(0, 10)
  const expected = counted
    .filter((entry) => entry.next_due_on <= until)
    .map((entry) => ({
      contract_id: entry.id,
      name: entry.name,
      due_on: entry.next_due_on,
      amount: amount(entry),
      currency: entry.currency,
      saving: entry.saving,
    }))
  const cents = (value: number) => (value / 100).toFixed(2)
  const total = expected.reduce((sum, entry) => sum + Math.round(Number(entry.amount) * 100), 0)
  return {
    until,
    totals: counted.length
      ? [
          {
            currency: 'EUR',
            fixed_per_month: cents(Math.round(year / 12)),
            fixed_per_year: cents(year),
            saving_per_month: '0.00',
            saving_per_year: '0.00',
            expected: cents(total),
          },
        ]
      : [],
    expected,
  }
}

function contractOf(body: Record<string, unknown>, contractId: string): Schemas['Contract'] {
  const account = state.accounts.find((entry) => entry.id === body.account_id)!
  return {
    ...(body as unknown as Schemas['ContractInput']),
    id: contractId,
    space_id: account.space.id,
    my_amount: String(body.amount),
    last_charge_on: null,
    cancel_by: null,
    ended: false,
  } as Schemas['Contract']
}

const emptyProject = {
  space_id: personalSpace.id,
  budget: null,
  closed_at: null,
  transactions: 0,
  spent: [],
}

/** A project with what the transactions in it add up to, each counted in full. */
function projectOf(project: Schemas['Project']): Schemas['Project'] {
  const held = state.transactions.filter((entry) => entry.project_ids.includes(project.id))
  const cents = held.reduce((sum, entry) => sum - Math.round(Number(entry.amount) * 100), 0)
  const left = project.budget ? Math.round(Number(project.budget.amount) * 100) - cents : null
  return {
    ...project,
    transactions: held.length,
    spent: held.length > 0 ? [{ currency: 'EUR', amount: (cents / 100).toFixed(2) }] : [],
    budget_left: left === null ? null : (left / 100).toFixed(2),
  }
}

/** Puts a transaction into a project, out of the other one of its space, or takes it out. */
function move(entry: Schemas['Transaction'], project: Schemas['Project'], add: boolean) {
  const others = entry.project_ids.filter(
    (other) => state.projects.find((item) => item.id === other)?.space_id !== project.space_id,
  )
  entry.project_ids = add
    ? [...others, project.id]
    : entry.project_ids.filter((other) => other !== project.id)
}

function act(action: string) {
  if (action === 'reset') {
    state = seed(Date.now())
    limited = null
    failing = false
    short = false
    sent = null
    answers = 'sentence'
  }
  if (action === 'short-history') short = true
  if (action === 'empty') {
    state = { ...state, accounts: [], transactions: [], pending: [], applications: [], connections: [] }
    Object.assign(state, { contracts: [], suggestions: [], rejections: [], budgets: [], goals: [] })
    state.projects = []
  }
  if (action === 'no-household') {
    state.household = null
    state.accounts = state.accounts.filter((account) => account.space.kind === 'personal')
    state.contracts = state.contracts.filter((entry) => entry.space_id === personalSpace.id)
    state.budgets = state.budgets.filter((entry) => entry.space_id === personalSpace.id)
    state.goals = state.goals.filter((entry) => entry.space_id === personalSpace.id)
    state.projects = state.projects.filter((entry) => entry.space_id === personalSpace.id)
  }
  if (action === 'invitation') {
    state.received = [
      {
        id: id(60),
        household_id: id(61),
        household_name: 'Flat share',
        invited_by_name: 'Robin',
        invited_by_email: 'robin@example.com',
        expires_at: new Date(Date.now() + 14 * 86_400_000).toISOString(),
      },
    ]
  }
  if (action === 'limit') limited = new Date(Date.now() + 3 * 3_600_000).toISOString()
  if (action === 'ending') {
    state.connections[0]!.consent_expires_at = new Date(Date.now() + 10 * 86_400_000).toISOString()
  }
  if (action === 'fail') failing = true
  if (action === 'recover') failing = false
  if (action === 'suggest') {
    // Two unsorted payments of the bakery get a suggestion.
    const open = state.transactions.filter((entry) => entry.counterparty_name === 'Corner Bakery')
    for (const entry of open.slice(0, 2)) {
      entry.suggestion = { category_id: categoryId(entry.space_id, 3), source: 'ai' }
    }
  }
  if (action === 'no-model') {
    Object.assign(state.ai, { available: false, model: null, daily_tokens: null, tokens_used: 0 })
    // A switch that stayed on can still be switched off.
    state.ai.spaces[0]!.enabled = true
  }
  // The person allowed the model. The answers of `no-sentence`, `limited` and `failed` differ.
  if (action === 'ask-on') state.ai.spaces[0]!.enabled = true
  if (action === 'no-sentence' || action === 'limited' || action === 'failed') {
    state.ai.spaces[0]!.enabled = true
    answers = action
  }
  if (action === 'new-transaction') {
    state.transactions.unshift({
      ...state.transactions[0]!,
      id: id(counter++),
      counterparty_name: 'Flower Stall',
    })
    publish()
  }
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', self)
  const path = url.pathname
  const method = request.method ?? 'GET'

  response.setHeader('Access-Control-Allow-Origin', appOrigin)
  response.setHeader('Access-Control-Allow-Credentials', 'true')
  response.setHeader('Vary', 'Origin')
  if (method === 'OPTIONS') {
    response.setHeader('Access-Control-Allow-Methods', 'GET, POST, PUT, PATCH, DELETE')
    response.setHeader('Access-Control-Allow-Headers', 'Content-Type')
    return send(response, 204)
  }

  if (path === '/health') return send(response, 200, {})
  if (path === '/__mock/sent') return send(response, 200, sent)
  if (path.startsWith('/__mock/')) {
    act(path.slice('/__mock/'.length))
    return send(response, 204)
  }

  if (path === '/v1/auth/login') {
    response.writeHead(302, {
      'Set-Cookie': `${cookie}=1; Path=/; HttpOnly; SameSite=Lax`,
      Location: `${appOrigin}/${url.searchParams.get('locale') ?? 'en-US'}`,
    })
    return response.end()
  }
  if (!request.headers.cookie?.includes(`${cookie}=1`)) return problem(response, 401, 'unauthenticated')

  const body = method === 'GET' ? {} : await read(request)
  if (method !== 'GET') sent = body
  const signOut = () => response.setHeader('Set-Cookie', `${cookie}=; Path=/; Max-Age=0`)
  const [, , resource, item, action, sub] = path.split('/')

  if (path === '/v1/auth/logout') {
    signOut()
    return send(response, 204)
  }
  if (resource === 'me') {
    if (method === 'DELETE') {
      signOut()
      return send(response, 204)
    }
    return send(response, 200, me())
  }
  if (resource === 'events') {
    response.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' })
    response.write(': connected\n\n')
    streams.add(response)
    request.on('close', () => streams.delete(response))
    return
  }

  if (resource === 'push') {
    if (item === 'config') return send(response, 200, { public_key: 'AQIDBA' })
    if (method === 'DELETE') return send(response, 204)
    return send(response, 201, { id: id(70) })
  }

  if (resource === 'households') {
    if (!item) {
      if (state.household) return problem(response, 409, 'household_exists')
      state.household = { id: id(counter++), name: String(body.name), members: [alex] }
      state.invitations = []
      return send(response, 201, state.household)
    }
    if (!state.household || item !== state.household.id) return problem(response, 404, 'not_found')
    if (action === 'leave') {
      state.household = null
      state.accounts = state.accounts.filter((account) => account.managed_by.user_id === alex.user_id)
      for (const account of state.accounts) Object.assign(account, { space: personalSpace, shares: [] })
      return send(response, 204)
    }
    if (action === 'invitations') {
      if (method === 'GET') return send(response, 200, page(state.invitations))
      if (method === 'DELETE') {
        const invitation = state.invitations.find((entry) => entry.id === sub)
        if (invitation) invitation.state = 'withdrawn'
        return send(response, 204)
      }
      const invitation = {
        id: id(counter++),
        email: String(body.email),
        state: 'open' as const,
        invited_by_name: alex.name,
        expires_at: new Date(Date.now() + 14 * 86_400_000).toISOString(),
      }
      state.invitations.unshift(invitation)
      return send(response, 201, invitation)
    }
    if (method === 'PATCH') state.household.name = String(body.name)
    return send(response, 200, state.household)
  }

  if (resource === 'invitations') {
    if (!item) return send(response, 200, page(state.received))
    const invitation = state.received.find((entry) => entry.id === item)
    if (!invitation) return problem(response, 404, 'not_found')
    if (action === 'accept') {
      if (state.household) return problem(response, 409, 'household_exists')
      state.household = { id: invitation.household_id, name: invitation.household_name, members: [alex] }
      state.invitations = []
    }
    state.received = state.received.filter((entry) => entry !== invitation)
    return action === 'accept' ? send(response, 200, state.household) : send(response, 204)
  }

  if (resource === 'accounts') {
    if (!item) {
      if (method === 'POST') {
        const account = {
          ...seed(Date.now()).accounts[0]!,
          id: id(counter++),
          name: String(body.name),
          kind: body.kind as 'cash',
          currency: String(body.currency),
          iban: null,
          space: personalSpace,
          shares: [],
          my_share_percent: '100',
          balance: { amount: String(body.balance), as_of: String(body.date) },
          my_balance: String(body.balance),
          connected: false,
          connection_state: null,
          synced_at: null,
        }
        state.accounts.push(account)
        return send(response, 201, account)
      }
      if (failing) return problem(response, 500, 'internal')
      return send(response, 200, page(state.accounts))
    }
    const account = state.accounts.find((entry) => entry.id === item)
    if (!account) return problem(response, 404, 'not_found')
    if (action === 'balance') {
      account.balance = { amount: String(body.amount), as_of: String(body.date) }
      account.my_balance = String(body.amount)
      return send(response, 200, account)
    }
    if (action === 'import-preview') return send(response, 200, previewOf(body))
    if (action === 'imports') {
      if (method === 'GET') {
        return send(response, 200, page(state.imports.filter((entry) => entry.account_id === account.id)))
      }
      if (method === 'DELETE') {
        state.imports = state.imports.filter((entry) => entry.id !== sub)
        return send(response, 204)
      }
      const inserted = 2 + (JSON.parse(String(body.include ?? '[]')) as number[]).length
      const entry = {
        id: id(counter++),
        account_id: account.id,
        created_at: new Date().toISOString(),
        format: 'csv' as const,
        inserted,
        first_date: today(),
        last_date: today(),
      }
      state.imports.unshift(entry)
      return send(response, 201, { import_id: entry.id, inserted })
    }
    if (action === 'assignment') {
      const shares = (body.shares ?? []) as { user_id: string; percent: string }[]
      if (body.household_id === null) Object.assign(account, { space: personalSpace, shares: [] })
      else {
        account.space = householdSpace
        const members = state.household?.members ?? []
        account.shares = members.map((member) => ({
          user_id: member.user_id,
          name: member.name,
          email: member.email,
          percent: body.shares
            ? (shares.find((share) => share.user_id === member.user_id)?.percent ?? '0')
            : '50',
        }))
        const total = account.shares.reduce((sum, share) => sum + Math.round(Number(share.percent) * 100), 0)
        if (total > 10_000) return problem(response, 422, 'shares_exceed')
        account.unassigned_percent = String((10_000 - total) / 100)
        account.my_share_percent =
          account.shares.find((share) => share.user_id === alex.user_id)?.percent ?? '0'
      }
      return send(response, 200, account)
    }
    if (method === 'PATCH') account.name = String(body.name)
    if (method === 'DELETE') {
      if (account.connected) return problem(response, 409, 'account_connected')
      state.accounts = state.accounts.filter((entry) => entry !== account)
      return send(response, 204)
    }
    return send(response, 200, account)
  }

  if (resource === 'net-worth') {
    const view = url.searchParams.get('view') as 'person' | 'household'
    if (view === 'household' && !state.household) return problem(response, 404, 'not_found')
    if (failing) return problem(response, 500, 'internal')
    return send(response, 200, netWorthOf(view, url.searchParams.get('month')!, state.accounts))
  }

  if (resource === 'statistics') {
    const query = url.searchParams
    const view = query.get('view') as 'person' | 'household'
    if (view === 'household' && !state.household) return problem(response, 404, 'not_found')
    if (failing) return problem(response, 500, 'internal')
    if (!item) {
      const figures = statisticsOf(view, query.get('month')!)
      return send(response, 200, state.accounts.length ? figures : { ...figures, currencies: [] })
    }
    // A few of the stored transactions stand for those behind any figure: money out for spending.
    const spent = query.get('figure') === 'spending'
    const unsorted = query.get('unsorted') === 'true'
    const behind = state.transactions
      .filter((entry) => !spent || entry.amount.startsWith('-'))
      .filter((entry) => !unsorted || !entry.category_id)
      .slice(0, 5)
    const items = behind.map((transaction) => {
      const shared = transaction.space_id === householdSpace.id && view === 'person'
      const counted = shared ? (Number(transaction.amount) / 2).toFixed(2) : transaction.amount
      return { transaction, counted_amount: counted }
    })
    return send(response, 200, page(items))
  }

  if (resource === 'pending-transactions') {
    const query = url.searchParams
    const text = (query.get('q') ?? '').toLowerCase()
    const items = state.pending.filter(
      (entry) =>
        (!query.get('account_id') || entry.account_id === query.get('account_id')) &&
        (!query.get('space_id') || entry.space_id === query.get('space_id')) &&
        (!query.get('from') || entry.date >= query.get('from')!) &&
        (!query.get('to') || entry.date <= query.get('to')!) &&
        `${entry.counterparty_name} ${entry.purpose}`.toLowerCase().includes(text),
    )
    return send(response, 200, page(items))
  }

  if (resource === 'contract-summary') {
    return send(response, 200, summaryOf(url.searchParams.get('scope')!))
  }

  if (resource === 'contracts') {
    if (method === 'GET') return send(response, 200, page(state.contracts))
    if (!item) {
      const created = contractOf(body, id(counter++))
      state.contracts.push(created)
      // A contract takes the suggestion of the same recipient with it.
      state.suggestions = state.suggestions.filter(
        (entry) => entry.counterparty_name !== created.counterparty_name,
      )
      return send(response, 201, created)
    }
    const index = state.contracts.findIndex((entry) => entry.id === item)
    if (index < 0) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.contracts.splice(index, 1)
      return send(response, 204)
    }
    state.contracts[index] = contractOf(body, item)
    return send(response, 200, state.contracts[index])
  }

  if (resource === 'contract-suggestions') {
    if (!item) return send(response, 200, page(state.suggestions))
    const suggestion = state.suggestions.find((entry) => entry.id === item)
    if (!suggestion) return problem(response, 404, 'not_found')
    const { space_id, account_id, counterparty_name, counterparty_iban } = suggestion
    const { amount, currency, interval, last_charge_on } = suggestion
    state.suggestions = state.suggestions.filter((entry) => entry !== suggestion)
    state.rejections.push({
      id: id(counter++),
      space_id,
      account_id,
      counterparty_name,
      counterparty_iban,
      amount,
      currency,
      interval,
      last_charge_on,
      suggestion,
    })
    return send(response, 204)
  }

  if (resource === 'contract-rejections') {
    if (!item) return send(response, 200, page(state.rejections))
    const rejection = state.rejections.find((entry) => entry.id === item)
    if (!rejection) return problem(response, 404, 'not_found')
    state.rejections = state.rejections.filter((entry) => entry !== rejection)
    state.suggestions.push(rejection.suggestion)
    return send(response, 204)
  }

  if (resource === 'categories') {
    if (!item) {
      if (method === 'GET') return send(response, 200, page(state.categories))
      const parent = state.categories.find((entry) => entry.id === body.parent_id)
      const category = {
        id: id(counter++),
        space_id: String(body.space_id),
        parent_id: parent?.id ?? null,
        key: null,
        name: String(body.name),
        kind: parent?.kind ?? (body.kind as 'spending'),
      }
      state.categories.push(category)
      return send(response, 201, category)
    }
    const category = state.categories.find((entry) => entry.id === item)
    if (!category) return problem(response, 404, 'not_found')
    if (method === 'PATCH') {
      category.name = body.name === null ? null : String(body.name)
      return send(response, 200, category)
    }
    const gone = state.categories
      .filter((entry) => entry.id === item || entry.parent_id === item)
      .map((entry) => entry.id)
    const users = [...state.transactions, ...state.rules].filter(
      (entry) => entry.category_id && gone.includes(entry.category_id),
    )
    const replacement = url.searchParams.get('replacement_id')
    if (users.length > 0 && !replacement) return problem(response, 409, 'category_in_use')
    for (const entry of users) entry.category_id = replacement!
    state.categories = state.categories.filter((entry) => !gone.includes(entry.id))
    return send(response, 204)
  }

  if (resource === 'forecast') {
    const view = url.searchParams.get('view') as 'person' | 'household'
    if (view === 'household' && !state.household) return problem(response, 404, 'not_found')
    if (failing) return problem(response, 500, 'internal')
    const forecast = forecastOf(view, today(), state.accounts, state.goals)
    if (short) {
      for (const entry of forecast.currencies) {
        Object.assign(entry, { full_months: 1, usual: null, months: [], left_per_month: null })
        Object.assign(entry, { goals_per_month: null, goals_state: null })
      }
    }
    return send(response, 200, forecast)
  }

  if (resource === 'projects') {
    if (!item) {
      if (method === 'GET') return send(response, 200, page(state.projects.map(projectOf)))
      const created = { ...emptyProject, ...(body as Partial<Schemas['Project']>), id: id(counter++) }
      state.projects.push(created as Schemas['Project'])
      return send(response, 201, projectOf(created as Schemas['Project']))
    }
    const found = state.projects.find((entry) => entry.id === item)
    if (!found) return problem(response, 404, 'not_found')
    const held = state.transactions.filter((entry) => entry.project_ids.includes(found.id))
    if (action === 'close' || action === 'reopen') {
      found.closed_at = action === 'close' ? new Date().toISOString() : null
      return send(response, 200, projectOf(found))
    }
    if (action === 'transactions' && method === 'GET') {
      const items = held.map((transaction) => ({ transaction, counted_amount: transaction.amount }))
      return send(response, 200, { items, next_cursor: null })
    }
    if (method === 'GET') {
      const project = projectOf(found)
      const currencies = project.spent.map(({ currency, amount }) => ({
        currency,
        spent: amount,
        categories: [{ category_ids: [], spent: amount, subcategories: [] }],
      }))
      return send(response, 200, { project, currencies })
    }
    if (method === 'DELETE' && !action) {
      state.projects = state.projects.filter((entry) => entry !== found)
      for (const entry of held) entry.project_ids = entry.project_ids.filter((other) => other !== found.id)
      return send(response, 204)
    }
    if (found.closed_at) return problem(response, 409, 'project_closed')
    if (action === 'transactions') {
      const entry = state.transactions.find((transaction) => transaction.id === sub)
      if (!entry) return problem(response, 404, 'not_found')
      move(entry, found, method === 'PUT')
      return method === 'PUT' ? send(response, 200, entry) : send(response, 204)
    }
    if (action === 'add-transactions' || action === 'remove-transactions') {
      const add = action === 'add-transactions'
      const skipped = new Map<Schemas['ProjectSkipReason'], number>()
      let changed = 0
      for (const wanted of body.transaction_ids as string[]) {
        const entry = state.transactions.find((transaction) => transaction.id === wanted)!
        const inside = entry.project_ids.includes(found.id)
        const reason =
          add && found.space_id === householdSpace.id && entry.space_id !== householdSpace.id
            ? 'not_household'
            : add === inside
              ? add
                ? 'already_in_project'
                : 'not_in_project'
              : null
        if (reason) skipped.set(reason, (skipped.get(reason) ?? 0) + 1)
        else {
          move(entry, found, add)
          changed++
        }
      }
      return send(response, 200, {
        changed,
        moved: 0,
        skipped: [...skipped].map(([reason, count]) => ({ reason, count })),
      })
    }
    Object.assign(found, body)
    return send(response, 200, projectOf(found))
  }

  if (resource === 'goals') {
    if (method === 'GET') {
      if (failing) return problem(response, 500, 'internal')
      return send(response, 200, page(state.goals))
    }
    const index = state.goals.findIndex((entry) => entry.id === item)
    if (item && index < 0) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.goals.splice(index, 1)
      return send(response, 204)
    }
    const input = body as unknown as Schemas['GoalInput']
    const taken = state.goals.some(
      (entry) => entry.id !== item && input.account_id !== null && entry.account_id === input.account_id,
    )
    if (taken) return problem(response, 409, 'goal_account_used')
    const account = state.accounts.find((entry) => entry.id === input.account_id)
    const saved = input.saved ?? account?.my_balance ?? null
    const before = state.goals[index]
    const changed: Schemas['Goal'] = {
      ...input,
      id: before?.id ?? id(counter++),
      space_id: before?.space_id ?? input.space_id,
      currency: before?.currency ?? input.currency,
      saved,
      missing: saved === null ? null : Math.max(Number(input.amount) - Number(saved), 0).toFixed(2),
      per_month: null,
      state: 'open',
    }
    if (before) state.goals[index] = changed
    else state.goals.push(changed)
    return send(response, before ? 200 : 201, changed)
  }

  if (resource === 'budgets') {
    if (method === 'GET') {
      if (failing) return problem(response, 500, 'internal')
      return send(response, 200, page(state.budgets))
    }
    if (!item) {
      const category = state.categories.find((entry) => entry.id === body.category_id)
      if (!category) return problem(response, 404, 'not_found')
      const input = body as unknown as Schemas['BudgetInput']
      const taken = state.budgets.some(
        (entry) =>
          entry.category_id === category.id &&
          entry.period === input.period &&
          entry.currency === input.currency,
      )
      if (taken) return problem(response, 409, 'budget_exists')
      const month = today().slice(0, 7)
      const created: Schemas['Budget'] = {
        ...input,
        id: id(counter++),
        space_id: category.space_id,
        category_ids: [category.id],
        carried: '0.00',
        available: input.amount,
        spent: '0.00',
        left: input.amount,
        expected: null,
        state: 'ok',
        from: month,
        to: month,
      }
      state.budgets.push(created)
      return send(response, 201, created)
    }
    const budget = state.budgets.find((entry) => entry.id === item)
    if (!budget) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.budgets = state.budgets.filter((entry) => entry !== budget)
      return send(response, 204)
    }
    Object.assign(budget, body, { available: String(body.amount) })
    return send(response, 200, budget)
  }

  if (resource === 'category-rules') {
    const matching = () => {
      const needle = String(body.counterparty ?? '').toLowerCase()
      return state.transactions.filter((entry) => entry.counterparty_name.toLowerCase().includes(needle))
    }
    if (item === 'preview') {
      const hit = matching()
      const changed = hit.filter((entry) => entry.category_id !== body.category_id)
      return send(response, 200, {
        matched: hit.length,
        changed: changed.length,
        items: hit.slice(0, 50).map((transaction) => ({
          transaction,
          changed: transaction.category_id !== body.category_id,
        })),
      })
    }
    if (method === 'GET') return send(response, 200, page(state.rules))
    if (method === 'DELETE') {
      state.rules = state.rules.filter((entry) => entry.id !== item)
      return send(response, 204)
    }
    const category = state.categories.find((entry) => entry.id === body.category_id)
    if (!category) return problem(response, 404, 'not_found')
    const rule = {
      ...(body as unknown as Schemas['CategoryRuleInput']),
      id: item ?? id(counter++),
      space_id: category.space_id,
      category_id: category.id,
    } as Schemas['CategoryRule']
    state.rules = [...state.rules.filter((entry) => entry.id !== rule.id), rule]
    return send(response, item ? 200 : 201, rule)
  }

  if (resource === 'conversations') {
    const ask = () => {
      const question = answeredQuestion(counter++, String(body.question))
      if (answers !== 'sentence') question.answer = null
      if (answers === 'limited')
        Object.assign(question.queries[0]!, {
          tool: 'contracts',
          from: '',
          to: '',
          category_ids: [],
          categories: [],
          space_id: personalSpace.id,
        })
      if (answers === 'failed')
        Object.assign(question, { state: 'failed', error_code: 'budget_spent', queries: [] })
      return question
    }
    if (!item) {
      if (method === 'GET') return send(response, 200, { items: state.conversations, next_cursor: null })
      const question = ask()
      const now = question.created_at
      const conversation = {
        id: id(counter++),
        title: question.question,
        has_household_data: false,
        created_at: now,
        updated_at: now,
        questions: [question],
      }
      state.conversations.unshift(conversation)
      return send(response, 201, conversation)
    }
    const conversation = state.conversations.find((entry) => entry.id === item)
    if (!conversation) return problem(response, 404, 'not_found')
    if (action === 'questions') {
      const question = ask()
      conversation.questions.push(question)
      return send(response, 201, question)
    }
    if (method === 'DELETE') {
      state.conversations = state.conversations.filter((entry) => entry !== conversation)
      return send(response, 204)
    }
    return send(response, 200, conversation)
  }
  if (resource === 'ai') return send(response, 200, state.ai)
  if (resource === 'spaces' && action === 'ai') {
    const space = state.ai.spaces.find((entry) => entry.space_id === item)
    if (!space) return problem(response, 404, 'not_found')
    if (body.enabled && !state.ai.available) return problem(response, 409, 'ai_unavailable')
    space.enabled = Boolean(body.enabled)
    return send(response, 200, space)
  }
  if (resource === 'transactions' && action === 'category-suggestion') {
    const entry = state.transactions.find((transaction) => transaction.id === item)
    if (!entry?.suggestion) return problem(response, 404, 'not_found')
    entry.suggestion = null
    return send(response, 204)
  }

  if (resource === 'transactions' && action === 'category') {
    const entry = state.transactions.find((transaction) => transaction.id === item)
    if (!entry) return problem(response, 404, 'not_found')
    const value = method === 'PUT' ? (body.category_id as string | null) : null
    entry.category_id = value
    entry.category_source = method === 'PUT' ? 'manual' : null
    entry.suggestion = null
    return send(response, 200, entry)
  }

  if (resource === 'transactions' && item) {
    const index = state.transactions.findIndex((entry) => entry.id === item)
    if (index < 0) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.transactions.splice(index, 1)
      return send(response, 204)
    }
    Object.assign(state.transactions[index]!, body)
    return send(response, 200, state.transactions[index])
  }

  if (resource === 'transactions' && method === 'POST') {
    const account = state.accounts.find((entry) => entry.id === body.account_id)
    if (!account) return problem(response, 404, 'not_found')
    const entry = {
      id: id(counter++),
      account_id: account.id,
      account_name: account.name,
      space_id: account.space.id,
      booking_date: String(body.booking_date),
      value_date: null,
      amount: String(body.amount),
      currency: account.currency,
      counterparty_name: String(body.counterparty_name),
      counterparty_iban: '',
      purpose: String(body.purpose),
      bank_code: '',
      merchant_category_code: '',
      source: 'manual' as const,
      category_id: null,
      category_source: null,
      suggestion: null,
      project_ids: [],
    }
    state.transactions.unshift(entry)
    return send(response, 201, entry)
  }

  if (resource === 'exports') {
    if (item === 'data') return send(response, 200, { accounts: state.accounts })
    response.writeHead(200, { 'Content-Type': 'text/csv; charset=utf-8' })
    return response.end('name\r\n')
  }

  if (resource === 'transactions') {
    const query = url.searchParams
    const wanted = query.get('category_id')
    const categories = state.categories
      .filter((entry) => entry.id === wanted || entry.parent_id === wanted)
      .map((entry) => entry.id)
    const text = (query.get('q') ?? '').toLowerCase()
    const items = state.transactions.filter(
      (entry) =>
        (!query.get('account_id') || entry.account_id === query.get('account_id')) &&
        (!query.get('space_id') || entry.space_id === query.get('space_id')) &&
        (!query.get('from') || entry.booking_date >= query.get('from')!) &&
        (!query.get('to') || entry.booking_date <= query.get('to')!) &&
        (!wanted || categories.includes(entry.category_id ?? '')) &&
        (query.get('unsorted') !== 'true' || entry.category_id === null) &&
        `${entry.counterparty_name} ${entry.purpose}`.toLowerCase().includes(text),
    )
    const start = Number(query.get('cursor') ?? 0)
    const end = start + Number(query.get('limit') ?? 50)
    return send(response, 200, {
      items: items.slice(start, end),
      next_cursor: end < items.length ? String(end) : null,
    })
  }

  if (resource === 'bank-applications') {
    if (method === 'GET') {
      return send(response, 200, {
        ...page(state.applications),
        redirect_url: 'https://api.example.com/v1/bank-callback',
      })
    }
    if (method === 'DELETE') {
      if (state.connections.length > 0) return problem(response, 409, 'application_in_use')
      state.applications = []
      return send(response, 204)
    }
    if (String(body.application_id).startsWith('wrong')) {
      return problem(response, 422, 'application_rejected')
    }
    const application = {
      id: id(counter++),
      provider: 'enablebanking',
      application_id: String(body.application_id),
      created_at: new Date().toISOString(),
    }
    state.applications = [application]
    return send(response, 201, application)
  }

  if (resource === 'banks') {
    const country = url.searchParams.get('country')!
    const names = country === 'DE' ? ['Demo Bank', 'Sample Savings Bank', 'Stub Bank'] : []
    return send(response, 200, page(names.map((name) => ({ name, country }))))
  }

  if (resource === 'bank-connections') {
    if (!item) {
      if (method === 'GET') return send(response, 200, page(state.connections))
      const connection = {
        id: id(counter++),
        bank_name: String(body.bank_name),
        bank_country: String(body.bank_country),
        state: 'pending' as const,
        consent_expires_at: null,
        last_synced_at: null,
        last_run: null,
        next_sync_possible_at: null,
        next_scheduled_sync_at: null,
      }
      state.connections.push(connection)
      return send(response, 201, connection)
    }
    const connection = state.connections.find((entry) => entry.id === item)
    if (!connection) return problem(response, 404, 'not_found')
    if (action === 'authorize') {
      // The bank is not part of the test: its page is the return to the app.
      return send(response, 200, {
        authorization_url: `${appOrigin}/${String(body.locale)}/bank-access?result=connected`,
      })
    }
    if (action === 'sync') {
      if (limited) return problem(response, 429, 'sync_limit_reached', { retry_at: limited })
      return send(response, 202)
    }
    state.connections = state.connections.filter((entry) => entry !== connection)
    return send(response, 204)
  }

  return problem(response, 404, 'not_found')
}).listen(port, '127.0.0.1', () => {
  console.log(`Mock API on ${self}`)
})
