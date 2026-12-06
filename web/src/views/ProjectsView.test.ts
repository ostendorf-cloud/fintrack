import { screen, within } from '@testing-library/vue'
import { describe, expect, it } from 'vitest'

import { createFixtureApi, fixtureIds } from '../api/fixtures'
import projects from '../i18n/locales/en/projects.json'
import { renderView } from '../testing/render'
import ProjectDetailView from './ProjectDetailView.vue'
import ProjectsView from './ProjectsView.vue'

describe('ProjectsView', () => {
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

  it('shows an empty state for a project without transactions', async () => {
    const api = createFixtureApi({
      listTransactions: () => Promise.resolve({ items: [] }),
    })
    await renderView(ProjectDetailView, api, { path: `/en/projects/${fixtureIds.garden}` })

    expect(await screen.findByText(projects.detail.emptyTitle)).toBeInTheDocument()
  })
})
