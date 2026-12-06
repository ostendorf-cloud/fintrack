import { screen, within } from '@testing-library/vue'
import { describe, expect, it } from 'vitest'

import { createFixtureApi, fixtureIds } from '../api/fixtures'
import type { Balance } from '../api/types'
import accounts from '../i18n/locales/en/accounts.json'
import { renderView } from '../testing/render'
import AccountsView from './AccountsView.vue'

describe('AccountsView', () => {
  it('shows the latest balance and the share of each account', async () => {
    await renderView(AccountsView, createFixtureApi())

    const main = await screen.findByRole('row', { name: /Main account/ })
    // Two balances exist, the newer one wins.
    expect(within(main).getByText('€1,534.20')).toBeInTheDocument()
    expect(main).not.toHaveTextContent('€1,200.50')
    expect(main).toHaveTextContent('100%')

    const shared = screen.getByRole('row', { name: /Shared account/ })
    expect(shared).toHaveTextContent('-€80.00')
    expect(shared).toHaveTextContent('50%')
    expect(shared).toHaveTextContent(accounts.kind.checking)
  })

  it('follows the cursor to find the latest balance', async () => {
    const pages: Record<string, { items: Balance[]; next_cursor?: string }> = {
      first: {
        items: [
          {
            id: 'b1',
            account_id: fixtureIds.checking,
            amount: '10.00',
            currency: 'EUR',
            as_of: '2026-01-01',
            source: 'manual',
          },
        ],
        next_cursor: 'second',
      },
      second: {
        items: [
          {
            id: 'b2',
            account_id: fixtureIds.checking,
            amount: '99.00',
            currency: 'EUR',
            as_of: '2026-12-01',
            source: 'manual',
          },
        ],
      },
    }
    const api = createFixtureApi({
      listBalances: (_id, range) => Promise.resolve(pages[range?.cursor ?? 'first']),
    })
    await renderView(AccountsView, api)

    expect(await screen.findAllByText('€99.00')).not.toHaveLength(0)
  })

  it('says so for an account without a balance', async () => {
    const api = createFixtureApi({ listBalances: () => Promise.resolve({ items: [] }) })
    await renderView(AccountsView, api)

    expect(await screen.findAllByText(accounts.noBalance)).toHaveLength(2)
  })

  it('shows an empty state without accounts', async () => {
    const api = createFixtureApi({ listAccounts: () => Promise.resolve({ items: [] }) })
    await renderView(AccountsView, api)

    expect(await screen.findByText(accounts.empty.title)).toBeInTheDocument()
  })

  it('formats the share in German', async () => {
    await renderView(AccountsView, createFixtureApi(), { locale: 'de' })

    const shared = await screen.findByRole('row', { name: /Shared account/ })
    expect(shared).toHaveTextContent(/50\s?%/)
    expect(shared).toHaveTextContent('Girokonto')
  })
})
