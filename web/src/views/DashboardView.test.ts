import { ApiError } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { screen, waitFor, within } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'

import { createFixtureApi } from '../api/fixtures'
import dashboard from '../i18n/locales/en/dashboard.json'
import shared from '../i18n/locales/en/shared.json'
import { currentMonth, shiftMonth } from '../lib/dates'
import { renderView } from '../testing/render'
import DashboardView from './DashboardView.vue'

describe('DashboardView', () => {
  it('shows the leftover of the month with its parts', async () => {
    await renderView(DashboardView, createFixtureApi())

    expect(await screen.findAllByText('€1,137.70')).not.toHaveLength(0)
    expect(screen.getByText('€2,500.00')).toBeInTheDocument()
    expect(screen.getByText(dashboard.fixedCosts).closest('div')).toHaveTextContent('€950.00')
    expect(screen.getByText('€412.30')).toBeInTheDocument()
  })

  it('lists the spending by category, largest first, with names', async () => {
    await renderView(DashboardView, createFixtureApi())

    const list = await screen.findByRole('list', { name: dashboard.categories.title })
    const rows = within(list).getAllByRole('listitem')
    expect(rows[0]).toHaveTextContent('Rent')
    expect(rows[0]).toHaveTextContent('€950.00')
    expect(rows[1]).toHaveTextContent('Groceries')
  })

  it('draws the trend with a summary and a table view', async () => {
    await renderView(DashboardView, createFixtureApi())

    const chart = await screen.findByRole('img', { name: new RegExp(dashboard.trend.title) })
    expect(chart.getAttribute('aria-label')).toContain('-€250.00')
    // The deficit month grows below the baseline.
    expect(chart.querySelectorAll('path[data-negative]')).toHaveLength(1)
    expect(screen.getByText(shared.showTable)).toBeInTheDocument()
  })

  it('asks for the six months ending in the chosen month and moves back', async () => {
    const api = createFixtureApi()
    const trend = vi.spyOn(api, 'trend')
    const leftover = vi.spyOn(api, 'leftover')
    await renderView(DashboardView, api)
    await screen.findAllByText('€1,137.70')

    const month = currentMonth()
    expect(trend).toHaveBeenCalledWith(shiftMonth(month, -5), month)

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: dashboard.month.previous }))
    await waitFor(() => expect(leftover).toHaveBeenLastCalledWith(shiftMonth(month, -1)))
  })

  it('disables the next month button on the current month', async () => {
    await renderView(DashboardView, createFixtureApi())
    await screen.findAllByText('€1,137.70')

    expect(screen.getByRole('button', { name: dashboard.month.next })).toBeDisabled()
  })

  it('shows empty states when the month has no data', async () => {
    const api = createFixtureApi({
      trend: () => Promise.resolve({ items: [] }),
      categorySpending: () => Promise.resolve({ items: [] }),
    })
    await renderView(DashboardView, api)

    expect(await screen.findByText(dashboard.trend.empty)).toBeInTheDocument()
    expect(screen.getByText(dashboard.categories.empty)).toBeInTheDocument()
  })

  it('shows an error state and loads again on retry', async () => {
    let calls = 0
    const api = createFixtureApi({
      leftover(month) {
        calls++
        return calls === 1
          ? Promise.reject(new ApiError({ code: 'internal', message: 'boom', status: 500 }))
          : Promise.resolve({
              month,
              currency: 'EUR',
              income: '1.00',
              fixed_costs: '0.00',
              spent: '0.00',
              leftover: '1.00',
            })
      },
    })
    await renderView(DashboardView, api)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: shared.loadError.retry }))

    expect(await screen.findAllByText('€1.00')).not.toHaveLength(0)
  })

  it('shows a negative spent and fixed costs as a net credit', async () => {
    const api = createFixtureApi({
      leftover: (month) =>
        Promise.resolve({
          month,
          currency: 'EUR',
          income: '100.00',
          fixed_costs: '-20.00',
          spent: '-35.00',
          leftover: '155.00',
        }),
    })
    await renderView(DashboardView, api)

    const spent = (await screen.findByText(dashboard.spent)).closest('div')
    const fixed = screen.getByText(dashboard.fixedCosts).closest('div')
    expect(spent).toHaveTextContent('-€35.00')
    expect(spent).toHaveTextContent(shared.netCredit)
    expect(fixed).toHaveTextContent('-€20.00')
    expect(fixed).toHaveTextContent(shared.netCredit)
  })

  it('warns when the category list is cut', async () => {
    const api = createFixtureApi({
      listCategories: () => Promise.resolve({ items: [], next_cursor: 'more' }),
    })
    await renderView(DashboardView, api)

    expect(await screen.findByText(shared.lookupsCut)).toBeInTheDocument()
  })

  it('renders the German strings and amounts', async () => {
    await renderView(DashboardView, createFixtureApi(), { locale: 'de' })

    // The no-break space before the currency is matched by \s.
    expect(await screen.findAllByText(/^1\.137,70\s€$/)).not.toHaveLength(0)
    expect(screen.getByText('Einnahmen')).toBeInTheDocument()
  })
})
