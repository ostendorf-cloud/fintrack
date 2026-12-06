// Renders a view with the router, both i18n layers and a client, the way main.ts wires
// the app. The locale defaults to English so a test reads the English strings.
import { createGovueI18n } from '@ostendorf-cloud/govue'
import { fireEvent, render, screen, waitFor } from '@testing-library/vue'
import { expect } from 'vitest'
import type { Component } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'

import type { FintrackApi } from '../api/client'
import { apiKey } from '../api/key'
import { createAppI18n, type Locale } from '../i18n'

const stub = { template: '<div />' }

/** choose opens a govue select and picks an option the way govue's own tests do. */
export async function choose(trigger: HTMLElement, option: string): Promise<void> {
  await fireEvent.keyDown(trigger, { key: 'ArrowDown' })
  const item = screen.getByRole('option', { name: option })
  item.focus()
  await fireEvent.keyDown(item, { key: 'Enter' })
  // The open list hides the rest of the page from the accessibility tree until it closes.
  await waitFor(() => expect(screen.queryByRole('listbox')).toBeNull())
}

export async function renderView(
  view: Component,
  api: FintrackApi,
  options: { locale?: Locale; path?: string } = {},
) {
  const locale = options.locale ?? 'en'
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/:locale',
        children: [
          { path: '', name: 'dashboard', component: stub },
          { path: 'projects', name: 'projects', component: stub },
          { path: 'projects/:id', name: 'project', component: view },
          { path: 'tax', name: 'tax', component: stub },
        ],
      },
    ],
  })
  await router.push(options.path ?? `/${locale}/`)
  const i18n = createAppI18n(locale)
  const result = render(view, {
    global: {
      plugins: [router, i18n, createGovueI18n({ i18n })],
      provide: { [apiKey as symbol]: api },
    },
  })
  return { ...result, router, i18n }
}
