// SPDX-License-Identifier: Elastic-2.0

// Writes screenshots of the built web app against the mock API with the demo data of data.ts, to
// look at them. Run `task build:web` first, then in apps/app:
// `E2E_APP_PORT=<port> E2E_API_PORT=<port> node e2e/screenshot.ts <folder>`.
import { spawn } from 'node:child_process'
import { mkdir } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'

const folder = process.argv[2]
const { E2E_APP_PORT: appPort, E2E_API_PORT: apiPort } = process.env
if (!folder || !appPort || !apiPort) {
  console.error('Usage: E2E_APP_PORT=<port> E2E_API_PORT=<port> node e2e/screenshot.ts <folder>')
  process.exit(2)
}
const app = `http://127.0.0.1:${appPort}`
const api = `http://127.0.0.1:${apiPort}`
process.env.E2E_APP_ORIGIN = app
process.env.E2E_API_URL = api

const servers = ['mock-api.ts', 'static-server.ts'].map((file) =>
  spawn(process.execPath, [fileURLToPath(new URL(file, import.meta.url))], {
    stdio: ['ignore', 'ignore', 'inherit'],
  }),
)

async function ready(url: string) {
  for (let attempt = 0; attempt < 200; attempt++) {
    try {
      if ((await fetch(url)).ok) return
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
  }
  throw new Error(`${url} does not answer`)
}

const shots = [
  { name: 'accounts-en-light', max: 2000, locale: 'en-US', mode: 'light', path: '', width: 1280 },
  {
    name: 'account-de-dark',
    max: 900,
    locale: 'de-DE',
    mode: 'dark',
    path: '/accounts/01970000-0000-7000-8000-000000000103',
    width: 1280,
  },
  { name: 'bank-access-360', max: 2400, locale: 'en-US', mode: 'light', path: '/bank-access', width: 360 },
  { name: 'household-en-light', max: 2000, locale: 'en-US', mode: 'light', path: '/household', width: 1280 },
] as const

try {
  await ready(`${api}/health`)
  await ready(`${app}/config.json`)
  await mkdir(folder, { recursive: true })
  const browser = await chromium.launch()
  for (const shot of shots) {
    const context = await browser.newContext({
      locale: shot.locale,
      colorScheme: shot.mode,
      viewport: { width: shot.width, height: 800 },
      reducedMotion: 'reduce',
    })
    await context.addCookies([{ name: 'mock_session', value: '1', url: api }])
    const page = await context.newPage()
    await page.goto(`${app}/${shot.locale}${shot.path}`)
    await page.getByRole('main').getByRole('heading', { level: 2 }).first().waitFor()
    await page.waitForTimeout(600)
    // The viewport grows to the page, so that the sidebar reaches the bottom of the picture. A long
    // list of transactions is cut off.
    const full = await page.evaluate(() => document.documentElement.scrollHeight)
    await page.setViewportSize({ width: shot.width, height: Math.min(Math.max(full, 800), shot.max) })
    await page.screenshot({ path: `${folder}/${shot.name}.png` })
    await context.close()
  }
  await browser.close()
} finally {
  for (const server of servers) server.kill()
}
