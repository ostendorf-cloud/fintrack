import { createGovueI18n } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/vue'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'

import { createMockApi, mockOperator } from '../api/mock'
import { createAppI18n } from '../i18n'
import login from '../i18n/locales/en/login.json'
import { createSession, sessionKey } from '../session'
import LoginView from './LoginView.vue'

const en = { login }

const stub = { template: '<div />' }

async function renderLogin(path = '/en/login') {
  const api = createMockApi()
  const session = createSession(api)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/:locale',
        children: [
          { path: 'login', name: 'login', component: LoginView, meta: { public: true } },
          { path: '', name: 'dashboard', component: stub },
          { path: 'tax', name: 'tax', component: stub },
        ],
      },
    ],
  })
  await router.push(path)
  const i18n = createAppI18n('en')
  render(LoginView, {
    global: {
      plugins: [router, i18n, createGovueI18n({ i18n })],
      provide: { [sessionKey as symbol]: session },
    },
  })
  return { api, router }
}

describe('LoginView', () => {
  it('renders the form with email and password fields', async () => {
    await renderLogin()

    expect(screen.getByRole('heading', { name: en.login.title })).toBeInTheDocument()
    expect(screen.getByLabelText(new RegExp(en.login.email))).toBeInTheDocument()
    expect(screen.getByLabelText(new RegExp(en.login.password))).toBeInTheDocument()
  })

  it('signs in and goes to the dashboard', async () => {
    const { api, router } = await renderLogin()
    const user = userEvent.setup()
    await user.type(screen.getByLabelText(new RegExp(en.login.email)), mockOperator.email)
    await user.type(screen.getByLabelText(new RegExp(en.login.password)), mockOperator.password)
    await user.click(screen.getByRole('button', { name: en.login.submit }))

    await waitFor(() => expect(router.currentRoute.value.name).toBe('dashboard'))
    expect(api.signedIn).toBe(true)
  })

  it('goes back to the page named in redirect', async () => {
    const { router } = await renderLogin('/en/login?redirect=/en/tax')
    const user = userEvent.setup()
    await user.type(screen.getByLabelText(new RegExp(en.login.email)), mockOperator.email)
    await user.type(screen.getByLabelText(new RegExp(en.login.password)), mockOperator.password)
    await user.click(screen.getByRole('button', { name: en.login.submit }))

    await waitFor(() => expect(router.currentRoute.value.name).toBe('tax'))
  })

  it('shows the 401 error and stays on the login for a wrong password', async () => {
    const { router } = await renderLogin()
    const user = userEvent.setup()
    await user.type(screen.getByLabelText(new RegExp(en.login.email)), mockOperator.email)
    await user.type(screen.getByLabelText(new RegExp(en.login.password)), 'wrong')
    await user.click(screen.getByRole('button', { name: en.login.submit }))

    expect(await screen.findByRole('alert')).toHaveTextContent(en.login.errors.unauthenticated)
    expect(router.currentRoute.value.name).toBe('login')
  })

  it('asks for both fields before it sends a request', async () => {
    const { api } = await renderLogin()
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: en.login.submit }))

    expect(await screen.findByText(en.login.validation.email)).toBeInTheDocument()
    expect(api.signedIn).toBe(false)
  })
})
