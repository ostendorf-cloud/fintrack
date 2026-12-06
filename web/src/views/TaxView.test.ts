import { screen, waitFor } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'

import { createFixtureApi } from '../api/fixtures'
import shared from '../i18n/locales/en/shared.json'
import tax from '../i18n/locales/en/tax.json'
import { choose, renderView } from '../testing/render'
import TaxView from './TaxView.vue'

const year = new Date().getFullYear()

describe('TaxView', () => {
  it('lists the flagged transactions and their total', async () => {
    await renderView(TaxView, createFixtureApi())

    expect(await screen.findByRole('row', { name: /Seaside Hotel/ })).toBeInTheDocument()
    expect(screen.queryByRole('row', { name: /Corner Market/ })).toBeNull()
    expect(screen.getByText('Total in EUR')).toBeInTheDocument()
    expect(screen.getByText('-€640.00', { selector: 'dd' })).toBeInTheDocument()
  })

  it('points the download link at the export of the chosen year', async () => {
    await renderView(TaxView, createFixtureApi())

    const link = await screen.findByRole('link', { name: `Download CSV for ${year}` })
    expect(link).toHaveAttribute('href', `/api/v1/tax/${year}/export`)
    expect(link).toHaveAttribute('download')
  })

  it('sums per currency without float error', async () => {
    const api = createFixtureApi({
      taxTransactions: () =>
        Promise.resolve({
          items: [
            { ...createFixtureApi().transactions[1], id: 'a', amount: '-0.10' },
            { ...createFixtureApi().transactions[1], id: 'b', amount: '-0.20' },
          ],
        }),
    })
    await renderView(TaxView, api)

    expect(await screen.findByText('-€0.30', { selector: 'dd' })).toBeInTheDocument()
  })

  it('loads another year and updates the link', async () => {
    const api = createFixtureApi()
    const list = vi.spyOn(api, 'taxTransactions')
    await renderView(TaxView, api)
    await screen.findByRole('row', { name: /Seaside Hotel/ })

    await choose(screen.getByRole('combobox', { name: tax.year }), String(year - 1))

    await waitFor(() => expect(list).toHaveBeenLastCalledWith(year - 1, { limit: 500 }))
    expect(await screen.findByText(`Nothing flagged for ${year - 1}`)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: `Download CSV for ${year - 1}` })).toHaveAttribute(
      'href',
      `/api/v1/tax/${year - 1}/export`,
    )
  })

  it('says when the list is cut at the page limit', async () => {
    const api = createFixtureApi({
      taxTransactions: () =>
        Promise.resolve({ items: createFixtureApi().transactions.slice(1, 2), next_cursor: 'x' }),
    })
    await renderView(TaxView, api)

    expect(await screen.findByText(tax.truncated)).toBeInTheDocument()
    // A partial sum would mislead, so no total is shown.
    expect(screen.queryByText('Total in EUR')).toBeNull()
  })

  it('keeps the download link usable when the list fails to load', async () => {
    const api = createFixtureApi({ taxTransactions: () => Promise.reject(new Error('down')) })
    await renderView(TaxView, api)

    expect(await screen.findByRole('button', { name: shared.loadError.retry })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: `Download CSV for ${year}` })).toBeInTheDocument()
  })
})
