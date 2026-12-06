import { describe, expect, it } from 'vitest'
import { createMemoryHistory } from 'vue-router'

import { createMockApi } from '../api/mock'
import { createSession } from '../session'
import { createAppRouter, routeModules, routes } from '.'
import { navigationEntries } from './meta'

/** baseName turns './routes/tax.ts' into 'tax'. */
function baseName(path: string): string {
  return path.replace(/^.*\//, '').replace(/\.ts$/, '')
}

describe('routes', () => {
  it('has the shell routes', () => {
    const names = routes.map((r) => r.name)
    expect(names).toEqual(
      expect.arrayContaining(['login', 'dashboard', 'accounts', 'transactions', 'projects', 'tax']),
    )
    expect(new Set(names).size).toBe(names.length)
  })

  // The frontend server answers /assets with the bundle and /api with the backend. A
  // route under either would never reach the app on a reload.
  it('keeps every route path off the prefixes the server owns', () => {
    const owned = ['/assets', '/api']
    for (const { path } of routes) {
      for (const prefix of owned) {
        expect(path === prefix || path.startsWith(`${prefix}/`), `${path} is under ${prefix}`).toBe(
          false,
        )
      }
    }
  })

  it('makes only the login public', () => {
    const open = routes.filter((r) => r.meta?.public === true).map((r) => r.name)
    expect(open).toEqual(['login'])
  })

  it('imports every route module file, and only those', () => {
    const files = Object.keys(import.meta.glob('./routes/*.ts'))
      .filter((p) => !p.endsWith('.test.ts'))
      .map(baseName)
      .sort()
    expect(Object.keys(routeModules).sort()).toEqual(files)
  })

  it('lists the navigation in order, without the login', () => {
    const entries = navigationEntries(routes).map((e) => e.name)
    expect(entries).toEqual([
      'dashboard',
      'accounts',
      'transactions',
      'projects',
      'tax',
      'connections',
    ])
  })
})

describe('createAppRouter', () => {
  it('sends an anonymous visitor of a protected path to the login', async () => {
    const router = createAppRouter(createSession(createMockApi()), createMemoryHistory())
    await router.push('/de/tax')

    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.redirect).toBe('/de/tax')
  })
})

describe('navigationEntries', () => {
  it('skips a route without meta.nav and a route without a name', () => {
    expect(
      navigationEntries([
        { path: '/a', name: 'a', component: { template: '<div />' } },
        { path: '/b', meta: { nav: { labelKey: 'b.nav', order: 1 } }, component: { template: '' } },
      ]),
    ).toEqual([])
  })
})
