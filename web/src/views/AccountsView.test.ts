import { ApiError } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { screen, waitFor, within } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'

import { createFixtureApi, fixtureIds } from '../api/fixtures'
import accounts from '../i18n/locales/en/accounts.json'
import { renderView } from '../testing/render'
import AccountsView from './AccountsView.vue'

const noBalance = accounts.noBalance.replace('{days}', '90')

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

  it('asks for a window of the last 90 days, not for every page', async () => {
    const api = createFixtureApi()
    const list = vi.spyOn(api, 'listBalances')
    await renderView(AccountsView, api)
    await screen.findByRole('row', { name: /Main account/ })

    const from = new Date(Date.now() - 90 * 86_400_000).toISOString().slice(0, 10)
    expect(list).toHaveBeenCalledTimes(2)
    expect(list).toHaveBeenCalledWith(fixtureIds.checking, { from, limit: 500 })
    expect(screen.queryByText(/more balances than one page/)).toBeNull()
  })

  it('says when the window holds more balances than one page', async () => {
    const api = createFixtureApi({
      listBalances: (id) =>
        Promise.resolve({
          items: [
            {
              id: 'b1',
              account_id: id,
              amount: '10.00',
              currency: 'EUR',
              as_of: '2026-12-01',
              source: 'manual',
            },
          ],
          next_cursor: 'more',
        }),
    })
    await renderView(AccountsView, api)

    expect(await screen.findAllByText(/more balances than one page/)).toHaveLength(1)
  })

  it('says so for an account without a balance in the window', async () => {
    const api = createFixtureApi({ listBalances: () => Promise.resolve({ items: [] }) })
    await renderView(AccountsView, api)

    expect(await screen.findAllByText(noBalance)).toHaveLength(2)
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

  it('edits the share inline and patches only the share', async () => {
    const api = createFixtureApi()
    const patch = vi.spyOn(api, 'patchAccount')
    await renderView(AccountsView, api)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit share of Shared account' }))

    const input = screen.getByLabelText(/Share of Shared account in percent/)
    await user.clear(input)
    await user.type(input, '33.33')
    await user.click(screen.getByRole('button', { name: accounts.share.save }))

    await waitFor(() =>
      expect(patch).toHaveBeenCalledWith(fixtureIds.shared, { share_percent: '33.33' }),
    )
    const row = await screen.findByRole('row', { name: /Shared account/ })
    await waitFor(() => expect(row).toHaveTextContent('33.33%'))
    expect(screen.queryByLabelText(/Share of Shared account in percent/)).toBeNull()
  })

  it.each([
    ['above 100', '100.5'],
    ['zero', '0'],
    ['negative', '-5'],
    ['signed with a plus', '+5'],
    ['not a number', 'abc'],
    ['empty', ''],
  ])('refuses a share that is %s without calling the api', async (_name, value) => {
    const api = createFixtureApi()
    const patch = vi.spyOn(api, 'patchAccount')
    await renderView(AccountsView, api)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit share of Shared account' }))

    const input = screen.getByLabelText(/Share of Shared account in percent/)
    await user.clear(input)
    if (value !== '') await user.type(input, value)
    await user.click(screen.getByRole('button', { name: accounts.share.save }))

    expect(await screen.findByText(accounts.share.invalid)).toBeInTheDocument()
    expect(patch).not.toHaveBeenCalled()
  })

  it('keeps the old share and shows the error when saving fails', async () => {
    const api = createFixtureApi({
      patchAccount: () =>
        Promise.reject(new ApiError({ code: 'internal', message: 'boom', status: 500 })),
    })
    await renderView(AccountsView, api)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit share of Shared account' }))
    const input = screen.getByLabelText(/Share of Shared account in percent/)
    await user.clear(input)
    await user.type(input, '40')
    await user.click(screen.getByRole('button', { name: accounts.share.save }))

    expect(await screen.findByText(accounts.share.error)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: accounts.share.cancel }))
    expect(await screen.findByRole('row', { name: /Shared account/ })).toHaveTextContent('50%')
  })
})
