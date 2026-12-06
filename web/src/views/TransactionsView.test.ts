import { ApiError } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { screen, waitFor, within } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'

import { createFixtureApi, fixtureIds } from '../api/fixtures'
import transactions from '../i18n/locales/en/transactions.json'
import { choose, renderView } from '../testing/render'
import TransactionsView from './TransactionsView.vue'

// The field is required, so its label carries a marker after the text.
const TAX_YEAR = new RegExp(`^${transactions.edit.taxYear}`)

async function openEditor(name: string) {
  const user = userEvent.setup()
  await user.click(await screen.findByRole('button', { name: `Edit transaction ${name}` }))
  return { user, dialog: await screen.findByRole('dialog') }
}

describe('TransactionsView', () => {
  it('lists the transactions with names, tags and tax flag', async () => {
    await renderView(TransactionsView, createFixtureApi())

    const hotel = await screen.findByRole('row', { name: /Seaside Hotel/ })
    expect(hotel).toHaveTextContent('Holiday')
    expect(hotel).toHaveTextContent('trip')
    expect(hotel).toHaveTextContent('Tax 2026')
    expect(hotel).toHaveTextContent('-€640.00')
    expect(screen.getByRole('row', { name: /Corner Market/ })).toHaveTextContent('Groceries')
  })

  it('sends the search text and the status with the filter', async () => {
    const api = createFixtureApi()
    const list = vi.spyOn(api, 'listTransactions')
    await renderView(TransactionsView, api)
    await screen.findByRole('row', { name: /Corner Market/ })

    const user = userEvent.setup()
    await user.type(screen.getByRole('searchbox', { name: transactions.filter.search }), 'hotel')
    await user.click(screen.getByRole('button', { name: transactions.filter.apply }))

    await waitFor(() =>
      expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'hotel' })),
    )
    expect(await screen.findByRole('row', { name: /Seaside Hotel/ })).toBeInTheDocument()
    expect(screen.queryByRole('row', { name: /Corner Market/ })).toBeNull()
  })

  it('filters by category through the select', async () => {
    const api = createFixtureApi()
    const list = vi.spyOn(api, 'listTransactions')
    await renderView(TransactionsView, api)
    await screen.findByRole('row', { name: /Corner Market/ })

    const user = userEvent.setup()
    await choose(screen.getByRole('combobox', { name: transactions.filter.category }), 'Groceries')
    await user.click(screen.getByRole('button', { name: transactions.filter.apply }))

    await waitFor(() =>
      expect(list).toHaveBeenLastCalledWith(
        expect.objectContaining({ category_id: fixtureIds.groceries }),
      ),
    )
  })

  it('refuses a malformed date and does not call the api', async () => {
    const api = createFixtureApi()
    const list = vi.spyOn(api, 'listTransactions')
    await renderView(TransactionsView, api)
    await screen.findByRole('row', { name: /Corner Market/ })
    list.mockClear()

    const user = userEvent.setup()
    await user.type(screen.getByLabelText(transactions.filter.from), '03.12.2026')
    await user.click(screen.getByRole('button', { name: transactions.filter.apply }))

    expect(await screen.findByText(transactions.filter.dateInvalid)).toBeInTheDocument()
    expect(list).not.toHaveBeenCalled()
  })

  it('patches only the fields the user changed', async () => {
    const api = createFixtureApi()
    const patch = vi.spyOn(api, 'patchTransaction')
    await renderView(TransactionsView, api)
    const { user, dialog } = await openEditor('Corner Market')

    await choose(
      within(dialog).getByRole('combobox', { name: transactions.edit.project }),
      'Garden',
    )
    await user.click(within(dialog).getByRole('button', { name: transactions.edit.save }))

    await waitFor(() => expect(patch).toHaveBeenCalledTimes(1))
    // The category stays out of the body, or it would become a manual field.
    expect(patch).toHaveBeenCalledWith(fixtureIds.txMarket, { project_id: fixtureIds.garden })
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(screen.getByRole('row', { name: /Corner Market/ })).toHaveTextContent('Garden')
  })

  it('sets the tax flag with year and note', async () => {
    const api = createFixtureApi()
    const patch = vi.spyOn(api, 'patchTransaction')
    await renderView(TransactionsView, api)
    const { user, dialog } = await openEditor('Corner Market')

    await user.click(within(dialog).getByRole('checkbox', { name: transactions.edit.taxFlag }))
    await user.clear(within(dialog).getByLabelText(TAX_YEAR))
    await user.type(within(dialog).getByLabelText(TAX_YEAR), '2025')
    await user.type(within(dialog).getByLabelText(transactions.edit.taxNote), 'tools')
    await user.click(within(dialog).getByRole('button', { name: transactions.edit.save }))

    await waitFor(() => expect(patch).toHaveBeenCalledTimes(1))
    expect(patch).toHaveBeenCalledWith(fixtureIds.txMarket, {
      tax_flag: { tax_year: 2025, note: 'tools' },
    })
  })

  it('blocks a tax year that is not four digits', async () => {
    const api = createFixtureApi()
    const patch = vi.spyOn(api, 'patchTransaction')
    await renderView(TransactionsView, api)
    const { user, dialog } = await openEditor('Corner Market')

    await user.click(within(dialog).getByRole('checkbox', { name: transactions.edit.taxFlag }))
    await user.clear(within(dialog).getByLabelText(TAX_YEAR))
    await user.type(within(dialog).getByLabelText(TAX_YEAR), '25')
    await user.click(within(dialog).getByRole('button', { name: transactions.edit.save }))

    expect(await within(dialog).findByText(transactions.edit.taxYearInvalid)).toBeInTheDocument()
    expect(patch).not.toHaveBeenCalled()
  })

  it('creates a rule that matches the creditor of the booking', async () => {
    const api = createFixtureApi()
    await renderView(TransactionsView, api)
    const { user, dialog } = await openEditor('Corner Market')

    await user.click(within(dialog).getByRole('button', { name: transactions.edit.createRule }))

    await waitFor(() => expect(api.rules).toHaveLength(1))
    expect(api.rules[0]).toMatchObject({
      match: { creditor: 'Corner Market' },
      category_id: fixtureIds.groceries,
      project_id: null,
      tax_flag: null,
      priority: 100,
    })
  })

  it('matches the debtor for an incoming booking', async () => {
    const api = createFixtureApi()
    await renderView(TransactionsView, api)
    const { user, dialog } = await openEditor('Example Employer')

    await choose(within(dialog).getByRole('combobox', { name: transactions.edit.category }), 'Rent')
    await user.click(within(dialog).getByRole('button', { name: transactions.edit.createRule }))

    await waitFor(() => expect(api.rules).toHaveLength(1))
    expect(api.rules[0]?.match).toEqual({ debtor: 'Example Employer' })
    expect(api.rules[0]?.category_id).toBe(fixtureIds.rent)
  })

  it('shows a failed save in the dialog and keeps it open', async () => {
    const api = createFixtureApi({
      patchTransaction: () =>
        Promise.reject(new ApiError({ code: 'internal', message: 'boom', status: 500 })),
    })
    await renderView(TransactionsView, api)
    const { user, dialog } = await openEditor('Corner Market')

    await choose(
      within(dialog).getByRole('combobox', { name: transactions.edit.project }),
      'Garden',
    )
    await user.click(within(dialog).getByRole('button', { name: transactions.edit.save }))

    expect(await within(dialog).findByText(transactions.edit.error)).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('shows an empty state when nothing matches', async () => {
    const api = createFixtureApi({ listTransactions: () => Promise.resolve({ items: [] }) })
    await renderView(TransactionsView, api)

    expect(await screen.findByText(transactions.empty.title)).toBeInTheDocument()
  })

  it('loads the next page through the cursor', async () => {
    const first = createFixtureApi().transactions.slice(0, 1)
    const second = createFixtureApi().transactions.slice(1, 2)
    const api = createFixtureApi({
      listTransactions: (filter) =>
        Promise.resolve(
          filter?.cursor === undefined ? { items: first, next_cursor: 'next' } : { items: second },
        ),
    })
    await renderView(TransactionsView, api)
    await screen.findByRole('row', { name: /Corner Market/ })
    expect(screen.queryByRole('row', { name: /Seaside Hotel/ })).toBeNull()

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: transactions.loadMore }))

    expect(await screen.findByRole('row', { name: /Seaside Hotel/ })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: transactions.loadMore })).toBeNull()
  })
})
