import { ApiError, ErrorCode } from '@ostendorf-cloud/govue'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

import { createMockApi, mockOperator } from '../api/mock'
import type { FintrackApi } from '../api/client'
import { createSession } from '../session'
import { createAuthGuard } from './guard'
import './meta'

const stub = { template: '<div />' }

function makeRouter(api: FintrackApi): Router {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/:locale(de|en)',
        children: [
          { path: 'login', name: 'login', component: stub, meta: { public: true } },
          { path: '', name: 'dashboard', component: stub },
          { path: 'accounts', name: 'accounts', component: stub },
          { path: 'about', name: 'about', component: stub, meta: { public: true } },
        ],
      },
    ],
  })
  router.beforeEach(createAuthGuard(createSession(api)))
  return router
}

describe('auth guard', () => {
  it('sends a visitor without a session to the login and keeps the wanted path', async () => {
    const router = makeRouter(createMockApi())
    await router.push('/en/accounts?tab=cards')

    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.params.locale).toBe('en')
    expect(router.currentRoute.value.query.redirect).toBe('/en/accounts?tab=cards')
  })

  it('lets a signed in operator open a protected route', async () => {
    const router = makeRouter(createMockApi({}, { signedIn: true }))
    await router.push('/de/accounts')

    expect(router.currentRoute.value.name).toBe('accounts')
  })

  it('sends a signed in operator from the login to the dashboard', async () => {
    const router = makeRouter(createMockApi({}, { signedIn: true }))
    await router.push('/de/login')

    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('lets a visitor without a session open the login and a public route', async () => {
    const router = makeRouter(createMockApi())
    await router.push('/de/login')
    expect(router.currentRoute.value.name).toBe('login')

    await router.push('/de/about')
    expect(router.currentRoute.value.name).toBe('about')
  })

  it('sends a visitor to the login when the session check fails with a server error', async () => {
    const api = createMockApi({
      me: () =>
        Promise.reject(new ApiError({ code: ErrorCode.internal, message: 'down', status: 500 })),
    })
    const router = makeRouter(api)
    await router.push('/de/accounts')

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('asks the server once per navigation chain after a sign in', async () => {
    let asked = 0
    const api = createMockApi({}, { signedIn: true })
    const me = api.me
    api.me = () => {
      asked++
      return me()
    }
    const router = makeRouter(api)
    await router.push('/de/accounts')
    await router.push('/de')
    await router.push('/de/accounts')

    expect(asked).toBe(1)
  })

  it('asks again after a sign out', async () => {
    const api = createMockApi()
    const session = createSession(api)
    await api.login(mockOperator.email, mockOperator.password)
    expect(await session.ensure()).toBe(true)

    await session.signOut()
    expect(await session.ensure()).toBe(false)
  })
})
