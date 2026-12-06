import { screen, within } from '@testing-library/vue'
import { describe, expect, it } from 'vitest'

import { createFixtureApi, fixtureIds } from '../api/fixtures'
import projects from '../i18n/locales/en/projects.json'
import shared from '../i18n/locales/en/shared.json'
import { renderView } from '../testing/render'
import ProjectDetailView from './ProjectDetailView.vue'
import ProjectsView from './ProjectsView.vue'

describe('ProjectsView', () => {
  it('warns when the project list is cut', async () => {
    const api = createFixtureApi({
      listProjects: () =>
        Promise.resolve({
          items: [
            {
              id: 'p1',
              name: 'Only',
              budget: null,
              currency: 'EUR',
              total_cost: '1.00',
              archived: false,
            },
          ],
          next_cursor: 'more',
        }),
    })
    await renderView(ProjectsView, api)

    expect(await screen.findByText(projects.truncated)).toBeInTheDocument()
  })

  it('lists projects with total cost and budget', async () => {
    await renderView(ProjectsView, createFixtureApi())

    const holiday = await screen.findByRole('row', { name: /Holiday/ })
    expect(holiday).toHaveTextContent('€1,234.50')
    expect(holiday).toHaveTextContent('€1,500.00')
    expect(within(holiday).getByRole('meter')).toHaveAttribute('aria-valuenow', '82.3')
    expect(within(holiday).getByRole('link', { name: 'Holiday' })).toHaveAttribute(
      'href',
      `/en/projects/${fixtureIds.holiday}`,
    )

    const garden = screen.getByRole('row', { name: /Garden/ })
    expect(garden).toHaveTextContent(projects.noBudget)
    expect(within(garden).queryByRole('meter')).toBeNull()
  })

  it('flags a project over its budget with a word', async () => {
    const api = createFixtureApi({
      listProjects: () =>
        Promise.resolve({
          items: [
            {
              id: 'p1',
              name: 'Kitchen',
              budget: '1000.00',
              currency: 'EUR',
              total_cost: '1000.01',
              archived: false,
            },
          ],
        }),
    })
    await renderView(ProjectsView, api)

    expect(await screen.findByText(projects.overBudget)).toBeInTheDocument()
  })

  it('shows a net refund as a credit and never over budget', async () => {
    const api = createFixtureApi({
      listProjects: () =>
        Promise.resolve({
          items: [
            {
              id: 'p1',
              name: 'Return',
              budget: '1000.00',
              currency: 'EUR',
              total_cost: '-1500.00',
              archived: false,
            },
          ],
        }),
    })
    await renderView(ProjectsView, api)

    const row = await screen.findByRole('row', { name: /Return/ })
    expect(row).toHaveTextContent('-€1,500.00')
    expect(row).toHaveTextContent(shared.netCredit)
    expect(within(row).getByRole('meter')).toHaveAttribute('aria-valuenow', '0')
    expect(within(row).queryByText(projects.overBudget)).toBeNull()
  })

  it('shows an empty state without projects', async () => {
    const api = createFixtureApi({ listProjects: () => Promise.resolve({ items: [] }) })
    await renderView(ProjectsView, api)

    expect(await screen.findByText(projects.empty.title)).toBeInTheDocument()
  })
})

describe('ProjectDetailView', () => {
  it('shows cost, budget, what is left and the transactions of the project', async () => {
    const api = createFixtureApi()
    await renderView(ProjectDetailView, api, { path: `/en/projects/${fixtureIds.holiday}` })

    expect(await screen.findByRole('heading', { name: 'Holiday' })).toBeInTheDocument()
    expect(screen.getByText('€1,234.50')).toBeInTheDocument()
    expect(screen.getByText('€1,500.00')).toBeInTheDocument()
    // 1500.00 minus 1234.50, subtracted on decimal strings.
    expect(screen.getByText(projects.detail.remaining)).toBeInTheDocument()
    expect(screen.getByText('€265.50')).toBeInTheDocument()
    expect(screen.getByText('Seaside Hotel')).toBeInTheDocument()
    expect(screen.queryByText('Corner Market')).toBeNull()
  })

  it('names the excess of a project over its budget', async () => {
    const api = createFixtureApi({
      getProject: () =>
        Promise.resolve({
          id: 'p1',
          name: 'Kitchen',
          budget: '1000.00',
          currency: 'EUR',
          total_cost: '1250.25',
          archived: false,
        }),
    })
    await renderView(ProjectDetailView, api, { path: '/en/projects/p1' })

    expect(await screen.findByText(projects.detail.overBy)).toBeInTheDocument()
    expect(screen.getByText('€250.25')).toBeInTheDocument()
  })

  it('shows a net credit with the full budget left', async () => {
    const api = createFixtureApi({
      getProject: () =>
        Promise.resolve({
          id: 'p1',
          name: 'Return',
          budget: '1000.00',
          currency: 'EUR',
          total_cost: '-1500.00',
          archived: false,
        }),
    })
    await renderView(ProjectDetailView, api, { path: '/en/projects/p1' })

    expect(await screen.findByText(shared.netCredit)).toBeInTheDocument()
    expect(screen.getByText('-€1,500.00')).toBeInTheDocument()
    expect(screen.queryByText(projects.detail.overBy)).toBeNull()
    expect(screen.getByText(projects.detail.remaining)).toBeInTheDocument()
    expect(screen.getByRole('meter')).toHaveAttribute('aria-valuenow', '0')
  })

  it('says when the transaction list is cut at 500', async () => {
    const api = createFixtureApi({
      listTransactions: () =>
        Promise.resolve({ items: createFixtureApi().transactions.slice(1, 2), next_cursor: 'x' }),
    })
    await renderView(ProjectDetailView, api, { path: `/en/projects/${fixtureIds.holiday}` })

    expect(await screen.findByText(projects.detail.truncated)).toBeInTheDocument()
  })

  it('shows an empty state for a project without transactions', async () => {
    const api = createFixtureApi({
      listTransactions: () => Promise.resolve({ items: [] }),
    })
    await renderView(ProjectDetailView, api, { path: `/en/projects/${fixtureIds.garden}` })

    expect(await screen.findByText(projects.detail.emptyTitle)).toBeInTheDocument()
  })
})
