import { screen } from '@testing-library/vue'
import { describe, expect, it } from 'vitest'

import { createFixtureApi } from '../api/fixtures'
import type { ConnectionStatus, ProviderConnection } from '../api/types'
import connections from '../i18n/locales/en/connections.json'
import { renderView } from '../testing/render'
import ConnectionsView from './ConnectionsView.vue'

const DAY_MS = 86_400_000

/** connection builds one invented connection that ends the given days from now. */
function connection(
  name: string,
  status: ConnectionStatus,
  days: number | null,
): ProviderConnection {
  return {
    id: `id-${name}`,
    kind: 'enablebanking',
    name,
    status,
    consent_expires_at: days === null ? null : new Date(Date.now() + days * DAY_MS).toISOString(),
    last_synced_at: null,
  }
}

function apiWith(items: ProviderConnection[], next_cursor?: string) {
  return createFixtureApi({ listConnections: () => Promise.resolve({ items, next_cursor }) })
}

describe('ConnectionsView', () => {
  it('shows the days left of an expiring connection as a warning', async () => {
    await renderView(ConnectionsView, apiWith([connection('Savings bank', 'expiring', 9.5)]))

    const row = await screen.findByRole('row', { name: /Savings bank/ })
    expect(row).toHaveTextContent(connections.status.expiring)
    const warning = screen.getByText('Consent ends in 10 days. Renew it soon.')
    expect(warning).toHaveClass('text-danger-text')
  })

  it('uses the singular for one day left', async () => {
    await renderView(ConnectionsView, apiWith([connection('Savings bank', 'expiring', 0.5)]))

    expect(await screen.findByText('Consent ends in 1 day. Renew it soon.')).toBeInTheDocument()
  })

  it('shows an expired connection with the date its consent ended', async () => {
    await renderView(ConnectionsView, apiWith([connection('Old bank', 'expired', -3)]))

    const row = await screen.findByRole('row', { name: /Old bank/ })
    expect(row).toHaveTextContent(connections.status.expired)
    expect(row).toHaveTextContent(/Consent ended on/)
    expect(screen.getByText(/Consent ended on/)).toHaveClass('text-danger-text')
  })

  it('shows an active connection without a warning', async () => {
    await renderView(ConnectionsView, apiWith([connection('Fresh bank', 'active', 60)]))

    const row = await screen.findByRole('row', { name: /Fresh bank/ })
    expect(row).toHaveTextContent(connections.status.active)
    expect(screen.getByText(/Consent valid until/)).not.toHaveClass('text-danger-text')
  })

  it('shows pending and error connections without a consent line', async () => {
    await renderView(
      ConnectionsView,
      apiWith([connection('New bank', 'pending', null), connection('Broken bank', 'error', null)]),
    )

    expect(await screen.findByRole('row', { name: /New bank/ })).toHaveTextContent(
      connections.status.pending,
    )
    expect(screen.getByRole('row', { name: /Broken bank/ })).toHaveTextContent(
      connections.status.error,
    )
    expect(screen.queryByText(/Consent/)).toBeNull()
  })

  it('says so when no connection exists', async () => {
    await renderView(ConnectionsView, apiWith([]))

    expect(await screen.findByText(connections.empty.title)).toBeInTheDocument()
  })

  it('says when the list is cut at the page limit', async () => {
    await renderView(ConnectionsView, apiWith([connection('Savings bank', 'active', 60)], 'x'))

    expect(await screen.findByText(connections.listCut)).toBeInTheDocument()
  })
})
