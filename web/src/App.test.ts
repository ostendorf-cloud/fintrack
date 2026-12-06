import { createGovueI18n } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'

import App from './App.vue'
import { apiKey } from './api/key'
import { createMockApi } from './api/mock'
import { createAppI18n } from './i18n'
import accounts from './i18n/locales/en/accounts.json'
import common from './i18n/locales/en/common.json'
import dashboard from './i18n/locales/en/dashboard.json'
import login from './i18n/locales/en/login.json'
import projects from './i18n/locales/en/projects.json'
import tax from './i18n/locales/en/tax.json'
import transactions from './i18n/locales/en/transactions.json'
import { createAppRouter } from './router'
import { createSession, sessionKey } from './session'

const en = { common, login, dashboard, accounts, transactions, projects, tax }

async function renderApp(path: string, signedIn: boolean) {
  const api = createMockApi({}, { signedIn })
  const logout = vi.spyOn(api, 'logout')
  const session = createSession(api)
  const router = createAppRouter(session, createMemoryHistory())
  await router.push(path)
  const i18n = createAppI18n('en')
  render(App, {
    global: {
      plugins: [router, i18n, createGovueI18n({ i18n })],
      provide: { [sessionKey as symbol]: session, [apiKey as symbol]: api },
    },
  })
  return { api, router, logout }
}

describe('App layout', () => {
  it('shows the navigation and the operator on a protected route', async () => {
    await renderApp('/en/accounts', true)

    const nav = await screen.findByRole('navigation', { name: en.common.mainNavigation })
    for (const label of ['dashboard', 'accounts', 'transactions', 'projects', 'tax'] as const) {
      expect(nav).toHaveTextContent(en[label].nav)
    }
    expect(screen.getByRole('button', { name: en.common.logout })).toBeInTheDocument()
  })

  it('calls logout and goes to the login', async () => {
    const { router, logout } = await renderApp('/en/accounts', true)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: en.common.logout }))

    await waitFor(() => expect(router.currentRoute.value.name).toBe('login'))
    expect(logout).toHaveBeenCalledTimes(1)
  })

  it('renders the login bare, without navigation or logout', async () => {
    await renderApp('/en/login', false)

    expect(await screen.findByRole('heading', { name: en.login.title })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: en.common.logout })).not.toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: en.common.mainNavigation })).toBeNull()
  })
})
