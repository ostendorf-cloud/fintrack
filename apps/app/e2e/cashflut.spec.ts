// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, Page, Route } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures'

const joint = '01970000-0000-7000-8000-000000000103'
const savings = '01970000-0000-7000-8000-000000000102'

const mock = (request: APIRequestContext, action: string) => request.post(`${apiOrigin}/__mock/${action}`)
const sent = async (request: APIRequestContext) => (await request.get(`${apiOrigin}/__mock/sent`)).json()

test.describe('sign-in', () => {
  for (const [locale, button, refused] of [
    ['en-US', 'Sign in', 'The sign-in did not finish. Start it again.'],
    ['de-DE', 'Anmelden', 'Die Anmeldung wurde nicht abgeschlossen. Starte sie neu.'],
  ] as const) {
    test(`leads to the API and names a refusal in ${locale}`, async ({ page }) => {
      await page.goto(`/${locale}/accounts/${joint}`)
      await expect(page).toHaveURL(`/${locale}/sign-in`)
      await page.goto(`/${locale}/sign-in?error=failed`)
      await expect(page.getByRole('alert')).toHaveText(refused)
      const link = page.getByRole('link', { name: button })
      await expect(link).toHaveAttribute('href', `${apiOrigin}/v1/auth/login?locale=${locale}`)
      await expectAccessible(page)
      await link.click()
      await expect(page).toHaveURL(`/${locale}`)
      await expect(page.getByRole('heading', { level: 2, name: 'Home' })).toBeVisible()
    })
  }
})

test.describe('signed in', () => {
  test.beforeEach(({ context }) => signIn(context))

  test('shows the accounts in two groups with the own part', async ({ page }) => {
    await page.goto('/en-US')
    await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Personal', 'Home'])
    const row = page.getByRole('listitem').filter({ hasText: 'Joint account' })
    await expect(row).toContainText('€3,456.78')
    await expect(row).toContainText('Your share 50%')
    await expect(row).toContainText('your part €1,728.39')
    await expect(row).toContainText('Unassigned 20%')
    await expectAccessible(page)
  })

  test('formats the amounts in German', async ({ page }) => {
    await page.goto('/de-DE')
    await expect(page.getByRole('listitem').filter({ hasText: 'Joint account' })).toContainText('3.456,78 €')
    await expectAccessible(page)
  })

  test('leads from an empty start page to the bank access', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Connect a bank' }).click()
    await expect(page).toHaveURL('/en-US/bank-access')
    await expect(page.getByRole('heading', { level: 1, name: 'Bank access' })).toBeFocused()
  })

  test.describe('when the accounts do not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers a retry', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US')
      await expect(page.getByRole('alert')).toContainText('Something went wrong on the server')
      await mock(request, 'recover')
      await page.getByRole('button', { name: 'Try again' }).click()
      await expect(page.getByRole('link', { name: 'Joint account' })).toBeVisible()
    })
  })

  test('changes the shares and refuses more than 100 percent', async ({ page, request }) => {
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Joint account' }).click()
    await page.getByRole('button', { name: 'Change shares' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Share of Alex in percent').fill('80')
    await expect(dialog.getByRole('status')).toContainText('at most')
    await expectAccessible(page)
    await dialog.getByLabel('Share of Alex in percent').fill('33.34')
    await expect(dialog.getByRole('status')).toContainText('unassigned 36.66%')
    await dialog.getByRole('button', { name: 'Save shares' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).shares).toEqual([
      { user_id: '01970000-0000-7000-8000-000000000001', percent: '33.34' },
      { user_id: '01970000-0000-7000-8000-000000000002', percent: '30' },
    ])
    await expect(page.getByText('36.66%')).toBeVisible()
  })

  test('names a member without a name by the address', async ({ page }) => {
    await page.route('**/v1/accounts/*', async (route) => {
      const response = await route.fetch()
      const account = (await response.json()) as { shares: { name: string }[] }
      for (const share of account.shares) share.name = ''
      await route.fulfill({ response, json: account })
    })
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Joint account' }).click()
    await expect(page.getByRole('term').filter({ hasText: 'sam@example.com' })).toBeVisible()
  })

  test('renames and deletes an account that no connection reads', async ({ page }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('button', { name: 'Rename account' }).click()
    await page.getByRole('dialog').getByLabel('Name').fill('Travel fund')
    await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Travel fund' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Delete account' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete account' }).click()
    await expect(page).toHaveURL('/en-US')
    await expect(page.getByRole('link', { name: 'Travel fund' })).toHaveCount(0)
  })

  test('adds an account to the household and takes it back', async ({ page, request }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('button', { name: 'Add to Home' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('button', { name: 'Take back' })).toBeVisible()
    await page.getByRole('button', { name: 'Take back' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Take back' }).click()
    await expect(page.getByRole('button', { name: 'Add to Home' })).toBeVisible()
    expect((await sent(request)).household_id).toBeNull()
  })

  test.describe('an account that is not there', () => {
    test.use({ allowStatuses: [401, 404] })
    test('says so', async ({ page }) => {
      await page.goto('/en-US/accounts/01970000-0000-7000-8000-000000000999')
      await expect(page.getByText('This account is not there')).toBeVisible()
    })
  })

  test('filters the transactions through the address and loads more', async ({ page, request }) => {
    await page.goto('/en-US/transactions')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(50)
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Load more' }).click()
    await expect(rows).toHaveCount(60)
    await page.getByLabel('Search name or purpose').fill('bakery')
    await expect(page).toHaveURL('/en-US/transactions?q=bakery')
    await expect(rows).toHaveCount(10)
    await page.reload()
    await expect(page.getByLabel('Search name or purpose')).toHaveValue('bakery')
    await page.getByRole('combobox', { name: 'Account' }).selectOption({ label: 'Joint account' })
    await expect(page).toHaveURL(/account_id=/)
    await expect(page.getByText('No transaction matches')).toBeVisible()
    await page.getByRole('button', { name: 'Clear filters' }).first().click()
    await expect(rows).toHaveCount(50)
    // A change on the server arrives through the events.
    await mock(request, 'new-transaction')
    await expect(page.getByText('Flower Stall', { exact: true })).toBeVisible()
  })

  test('corrects a category and makes a rule of it', async ({ page, request }) => {
    await page.goto('/en-US/transactions')
    await page
      .getByRole('button', { name: /^Category: Unsorted Corner Bakery/ })
      .first()
      .click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('combobox', { name: 'Category' })).toHaveAccessibleDescription(
      'Not sorted: no rule matches.',
    )
    await expectAccessible(page)
    await dialog.getByRole('combobox', { name: 'Category' }).selectOption({ label: 'Living › Groceries' })
    await dialog.getByRole('button', { name: 'Save category' }).click()
    await expect(dialog).toContainText('Create a rule too?')
    await dialog.getByRole('button', { name: 'Create rule' }).click()
    await expect(dialog.getByLabel('Name of the other side contains')).toHaveValue('Corner Bakery')
    await dialog.getByRole('button', { name: 'Show preview' }).click()
    await expect(dialog.getByRole('status')).toContainText('10 transactions match.')
    await expect(dialog.getByRole('status')).toContainText('Saving changes 9 transactions.')
    await expectAccessible(page)
    await dialog.getByLabel('Amount at least').fill('5,50')
    await expect(dialog.getByRole('status')).toContainText('The preview is outdated.')
    await dialog.getByRole('button', { name: 'Save rule' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({
      counterparty: 'Corner Bakery',
      amount_min: '5.50',
      priority: 100,
    })
    await expect(
      page.getByRole('button', { name: /^Category: Living › Groceries Corner Bakery/ }),
    ).toHaveCount(1)
  })

  test('ties the missing category of a rule to its select', async ({ page }) => {
    await page.goto('/en-US/rules')
    await page.getByRole('button', { name: 'Create rule' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Save rule' }).click()
    const select = dialog.getByRole('combobox', { name: 'Sort into' })
    await expect(select).toHaveAttribute('aria-invalid', 'true')
    await expect(select).toHaveAccessibleDescription('Choose a category.')
    await expectAccessible(page)
  })

  test.describe('when the categories do not load', () => {
    test.use({ allowStatuses: [401, 500] })

    test('says so on the button of a transaction', async ({ page }) => {
      await page.route(/\/v1\/categories/, (route) => route.fulfill({ status: 500, json: {} }))
      await page.goto('/en-US/transactions')
      await expect(page.getByRole('button', { name: /^Category: Not loaded/ }).first()).toBeVisible()
    })
  })

  test('accepts and dismisses a suggestion', async ({ page, request }) => {
    await mock(request, 'suggest')
    await page.goto('/en-US/transactions')
    const rows = page.getByRole('main').getByRole('listitem').filter({ hasText: 'AI suggests:' })
    await expect(rows).toHaveCount(2)
    await expect(rows.first()).toContainText('AI suggests: Living › Groceries')
    await expectAccessible(page)

    await rows
      .first()
      .getByRole('button', { name: /^Accept the suggestion for Corner Bakery, / })
      .click()
    await expect(rows).toHaveCount(1)
    expect(await sent(request)).toEqual({ category_id: expect.any(String) })
    // The buttons are gone, so the category of the row has the focus.
    await expect(
      page.getByRole('button', { name: /^Category: Living › Groceries Corner Bakery/ }),
    ).toBeFocused()

    await rows.getByRole('button', { name: /^Dismiss the suggestion for Corner Bakery, / }).click()
    await expect(rows).toHaveCount(0)
    await expect(page.getByText('The suggestion is dismissed.')).toBeVisible()
  })

  // The list behind a figure has its own reads and no category button.
  test('dismisses a suggestion behind a figure', async ({ page, request }) => {
    await mock(request, 'suggest')
    // No live event: the list has to be read again because of the choice itself.
    await page.route(/\/v1\/events/, (route) => route.fulfill({ status: 204 }))
    await page.goto('/en-US/statistics/transactions?currency=EUR&figure=spending')
    const row = page.getByRole('main').getByRole('listitem').filter({ hasText: 'Corner Bakery' })
    await row.getByRole('button', { name: /^Dismiss the suggestion for Corner Bakery, / }).click()
    await expect(row).not.toContainText('AI suggests:')
    await expect(row).toBeFocused()
    await expectAccessible(page)
  })

  test('keeps the focus when an accepted suggestion leaves the list', async ({ page, request }) => {
    await mock(request, 'suggest')
    await page.route(/\/v1\/events/, (route) => route.fulfill({ status: 204 }))
    await page.goto('/en-US/statistics/transactions?currency=EUR&figure=spending&unsorted=true')
    const list = page.getByRole('main').getByRole('list')
    const accept = page.getByRole('button', { name: /^Accept the suggestion for Corner Bakery, / })
    await expect(accept).toHaveCount(2)

    await accept.first().click()
    await expect(accept).toHaveCount(1)
    await expect(list).toBeFocused()
  })

  test('switches the suggestions on for both areas and shows the use', async ({ page, request }) => {
    await page.goto('/en-US/settings')
    const personal = page.getByRole('switch', { name: 'Use AI for my personal area' })
    const home = page.getByRole('switch', { name: 'Use AI for the household Home' })
    await expect(page.getByText('Model: example-model')).toBeVisible()
    await expect(page.getByText('50,000 of 200,000 tokens used today')).toBeVisible()
    await expect(home).toHaveAccessibleDescription(
      'This applies to all members. Questions read the household accounts only while this is on.',
    )
    await personal.click()
    await expect(personal).toBeChecked()
    await home.click()
    await expect(home).toBeChecked()
    expect(await sent(request)).toEqual({ enabled: true })
    await expectAccessible(page)
  })

  test('says that no model is set up and lets a switch be switched off', async ({ page, request }) => {
    await mock(request, 'no-model')
    await page.goto('/en-US/settings')
    await expect(page.getByText('The operator of this installation has set up no model.')).toBeVisible()
    const personal = page.getByRole('switch', { name: 'Use AI for my personal area' })
    const home = page.getByRole('switch', { name: 'Use AI for the household Home' })
    await expect(home).toBeDisabled()
    await expect(page.getByText('tokens used today')).toHaveCount(0)
    await expectAccessible(page)
    await personal.click()
    await expect(personal).not.toBeChecked()
    await expect(personal).toBeDisabled()
  })

  test('asks a question, shows the figures behind it and deletes the conversation', async ({
    page,
    request,
  }) => {
    await mock(request, 'ask-on')
    await page.goto('/en-US/questions')
    await expect(page.getByText('No question yet')).toBeVisible()
    await expectAccessible(page)
    await page.getByLabel('Your question').fill('What did groceries cost?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'What did groceries cost?' })).toBeVisible()
    await expect(page.getByText(/You spent €412\.30 on Groceries in \w+ \d{4}\./)).toBeVisible()
    await expect(page.getByRole('heading', { level: 3, name: 'Sums by category' })).toBeVisible()
    await expectAccessible(page)

    await page.getByLabel('A further question').fill('And the month before?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'And the month before?' })).toBeVisible()

    await page.getByRole('link', { name: 'Groceries: €412.30. Show the transactions.' }).first().click()
    await expect(page).toHaveURL(/statistics\/transactions\?view=person&currency=EUR&figure=spending/)
    await page.goBack()

    await page.getByRole('button', { name: 'Delete conversation' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete conversation' }).click()
    await expect(page.getByText('No question yet')).toBeVisible()
  })

  test('shows the tables alone and names why a question failed', async ({ page, request }) => {
    await mock(request, 'no-sentence')
    await page.goto('/en-US/questions')
    await page.getByLabel('Your question').fill('What did groceries cost?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByText('There is no sentence for this question.')).toBeVisible()
    await expect(page.getByRole('link', { name: /^Groceries: €412\.30/ })).toBeVisible()
    await mock(request, 'failed')
    await page.getByLabel('A further question').fill('And now?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByText('The model has used up its budget for today.')).toBeVisible()
    await expectAccessible(page)
  })

  test('says that the contracts of an old answer leave the household out', async ({ page, request }) => {
    await mock(request, 'limited')
    await page.goto('/en-US/questions')
    await page.getByLabel('Your question').fill('What are my fixed costs?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByText('My figures · Personal accounts only')).toBeVisible()
  })

  test('says that questions are switched off and leads to the settings', async ({ page }) => {
    await page.goto('/en-US/questions')
    await expect(page.getByText('AI is off for your personal area')).toBeVisible()
    await expect(page.getByLabel('Your question')).toBeDisabled()
    await expectAccessible(page)
    await page.getByRole('link', { name: 'Open the settings' }).click()
    await expect(page).toHaveURL(/\/settings$/)
  })

  test('takes a manual value back', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await page
      .getByRole('button', { name: /^Category: Mobility Bike Workshop/ })
      .first()
      .click()
    await page.getByRole('dialog').getByRole('button', { name: 'Sort automatically again' }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(page.getByRole('button', { name: /^Category: Mobility Bike Workshop/ })).toHaveCount(7)
  })

  test('filters the transactions by Unsorted and keeps it in the address', async ({ page }) => {
    await page.goto('/en-US/transactions')
    const filter = page.getByRole('combobox', { name: 'Category' })
    await filter.selectOption({ label: 'Unsorted' })
    await expect(page).toHaveURL('/en-US/transactions?unsorted=true')
    // A pending entry has no category, so it is not among the unsorted ones.
    await expect(page.getByText('Night Cinema')).toHaveCount(0)
    await expect(
      page.getByRole('main').getByRole('listitem').filter({ hasText: 'Green Grocer' }),
    ).toHaveCount(0)
    await page.reload()
    await expect(filter).toHaveValue('unsorted')
    await filter.selectOption({ label: 'Home: Living' })
    await expect(page).toHaveURL(/\?category_id=/)
    await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(10)
    // A category of the household stays with its area and goes with another one.
    const area = page.getByRole('combobox', { name: 'Area' })
    await area.selectOption({ label: 'Home' })
    await expect(page).toHaveURL(/category_id=/)
    await area.selectOption({ label: 'Personal' })
    await expect(page).not.toHaveURL(/category_id=/)
    await expect(page).toHaveURL(/space_id=/)
    await expect(filter).toHaveValue('')
    await expect(page.getByRole('main').getByRole('listitem').first()).toBeVisible()
  })

  test.describe('a category in use', () => {
    test.use({ allowStatuses: [401, 409] })
    test('is deleted only with a replacement', async ({ page }) => {
      await page.goto('/en-US/categories')
      await expectAccessible(page)
      await page.getByRole('button', { name: 'Delete Mobility' }).click()
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('button', { name: 'Delete category' }).click()
      await expect(dialog.getByRole('alert')).toContainText('Choose a category that takes over.')
      await expectAccessible(page)
      await dialog
        .getByRole('combobox', { name: 'Category that takes over' })
        .selectOption('01970000-0000-7000-8000-000000000205')
      await dialog.getByRole('button', { name: 'Delete category' }).click()
      await expect(dialog).toBeHidden()
      await expect(page.getByRole('heading', { level: 2, name: 'Mobility' })).toHaveCount(0)
    })
  })

  test('adds, renames and resets a category of the household', async ({ page }) => {
    await page.goto('/en-US/categories')
    await page.getByRole('combobox', { name: 'Area' }).selectOption({ label: 'Home' })
    await expect(page).toHaveURL(/\?space=/)
    await expect(
      page.getByRole('heading', { level: 2, name: 'Transfers between household accounts' }),
    ).toBeVisible()
    await page.getByRole('button', { name: 'Add subcategory Health' }).click()
    await page.getByRole('dialog').getByLabel('Name').fill('Pharmacy')
    await page.getByRole('dialog').getByRole('button', { name: 'Create category' }).click()
    await expect(page.getByRole('button', { name: 'Rename Pharmacy' })).toBeVisible()
    await page.getByRole('button', { name: 'Rename Health' }).click()
    await page.getByRole('dialog').getByLabel('Name').fill('Body')
    await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
    await page.getByRole('button', { name: 'Rename Body' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Use the standard name' }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'Health' })).toBeVisible()
  })

  test('lists, changes and deletes rules', async ({ page, request }) => {
    await page.goto('/de-DE/rules')
    await expect(page.getByRole('main')).toContainText('Betrag mindestens 5')
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Bearbeiten Leben › Lebensmittel' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel('Betrag mindestens')).toHaveValue('5')
    await dialog.getByLabel('Priorität').fill('0')
    await dialog.getByRole('button', { name: 'Regel speichern' }).click()
    await expect(dialog.getByText('Gib eine ganze Zahl von 1 bis 1000 ein.')).toBeVisible()
    await expectAccessible(page)
    await dialog.getByLabel('Priorität').fill('10')
    await dialog.getByRole('button', { name: 'Regel speichern' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).priority).toBe(10)
    await page.getByRole('button', { name: 'Löschen Leben › Lebensmittel' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Löschen' }).click()
    await expect(page.getByText('Noch keine Regeln')).toBeVisible()
  })

  test('invites, withdraws and leaves the household', async ({ page }) => {
    await page.goto('/en-US/household')
    await page.getByLabel('Email address').fill('robin@example.com')
    await page.getByRole('button', { name: 'Invite' }).click()
    await expect(page.getByText('No email is sent.')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Withdraw robin@example.com' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Withdraw' }).click()
    await expect(page.getByRole('button', { name: 'Withdraw robin@example.com' })).toHaveCount(0)
    await page.getByRole('button', { name: 'Leave household' }).click()
    await expect(page.getByRole('alertdialog')).toContainText('the others no longer see them')
    await page.getByRole('alertdialog').getByRole('button', { name: 'Leave household' }).click()
    await expect(page.getByText('You are in no household')).toBeVisible()
  })

  test('creates a household and accepts an invitation in German', async ({ page, request }) => {
    await mock(request, 'no-household')
    await mock(request, 'invitation')
    await page.goto('/de-DE')
    await page.getByRole('link', { name: 'Auf der Seite Haushalt annehmen oder ablehnen' }).click()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Annehmen Flat share' }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'Flat share' })).toBeVisible()

    await mock(request, 'reset')
    await mock(request, 'no-household')
    await page.reload()
    await page.getByRole('button', { name: 'Haushalt anlegen' }).click()
    await page.getByRole('dialog').getByLabel('Name des Haushalts').fill('Zuhause')
    await page.getByRole('dialog').getByRole('button', { name: 'Haushalt anlegen' }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'Zuhause' })).toBeVisible()
  })

  test('sets up the application and connects a bank', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/bank-access')
    await expect(page.getByText('https://api.example.com/v1/bank-callback')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Save application' }).click()
    await expect(page.getByText('Choose the file with the private key.', { exact: true })).toBeVisible()
    await page.getByLabel('Application ID').fill('00000000-aaaa-4bbb-8ccc-111111111111')
    const file = page.getByLabel('Private key file')
    await file.setInputFiles({ name: 'a.pem', mimeType: 'text/plain', buffer: Buffer.from('nothing') })
    await expect(page.getByText('This file holds no private key.')).toBeVisible()
    // Not a key: only the frame that the page looks for.
    const pem = '-----BEGIN PRIVATE KEY-----\nZGVtbw==\n-----END PRIVATE KEY-----\n'
    await file.setInputFiles({ name: 'a.pem', mimeType: 'text/plain', buffer: Buffer.from(pem) })
    await page.getByRole('button', { name: 'Save application' }).click()
    await expect(page.getByRole('heading', { name: 'Add a connection' })).toBeVisible()
    expect((await sent(request)).private_key).toBe(pem)
    await page.getByRole('combobox', { name: 'Bank' }).selectOption('Stub Bank')
    await page.getByRole('button', { name: 'Connect bank' }).click()
    await expect(page).toHaveURL('/en-US/bank-access?result=connected')
    await expect(page.getByText('Bank connected')).toBeVisible()
    await expect(page.getByRole('heading', { level: 3, name: /Stub Bank/ })).toBeVisible()
  })

  test.describe('the limit of syncs', () => {
    test.use({ allowStatuses: [401, 429] })
    test('names when the next one is possible', async ({ page, request }) => {
      await mock(request, 'limit')
      await page.goto('/en-US/bank-access')
      await page.getByRole('button', { name: 'Sync now' }).click()
      await expect(page.getByText(/The next sync is possible on/)).toBeVisible()
    })
  })

  test('shows the pending transactions above the booked ones', async ({ page }) => {
    await page.goto('/en-US/transactions')
    const section = page.getByRole('region', { name: 'Pending' })
    await expect(section.getByRole('listitem')).toHaveCount(2)
    await expect(section).toContainText('They count in no sum.')
    await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Pending', 'Booked'])
    await expectAccessible(page)

    await page.goto(`/en-US/accounts/${joint}`)
    await expect(section.getByRole('listitem')).toHaveText(/Corner Kiosk/)
    await expectAccessible(page)

    await page.goto(`/en-US/accounts/${savings}`)
    await expect(page.getByText('This account has no transactions yet.')).toBeVisible()
    await expect(section).toHaveCount(0)
  })

  test('warns about an ended consent everywhere but on the bank access', async ({ page }) => {
    await page.goto('/en-US')
    const banner = page.getByRole('region', { name: 'Consent of your banks' })
    await expect(banner).toContainText('Sample Savings Bank: the consent has ended.')
    await expectAccessible(page)
    await banner.getByRole('link', { name: 'Open Bank access' }).click()
    await expect(page.getByRole('heading', { level: 3 }).first()).toBeVisible()
    await expect(banner).toHaveCount(0)
  })

  test('names the next run and a consent that ends soon', async ({ page, request }) => {
    await mock(request, 'ending')
    await page.goto('/en-US/bank-access')
    const card = page.getByRole('listitem').filter({ hasText: 'Demo Bank' })
    await expect(card.getByRole('term').filter({ hasText: 'Next run' })).toBeVisible()
    await expect(card).toContainText('Renew it now, so that Cashflut keeps reading this bank.')
    await expectAccessible(page)
    await page.goto('/en-US')
    await expect(page.getByRole('region', { name: 'Consent of your banks' })).toContainText(
      'Demo Bank: the consent ends on',
    )
  })

  test('reads the transactions again after a new account', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await expect(page.getByText('Corner Bakery', { exact: true }).first()).toBeVisible()
    await page.getByRole('link', { name: 'Accounts', exact: true }).click()
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name').fill('Cash box')
    await dialog.getByLabel('Balance today').fill('50')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Cash box' })).toBeVisible()
    // Without an event of the server, and before the list is old enough to be read again anyway.
    const read = page.waitForRequest((r) => new URL(r.url()).pathname.endsWith('/v1/transactions'), {
      timeout: 3000,
    })
    await page.getByRole('link', { name: 'Transactions', exact: true }).click()
    await read
  })

  test('keeps a manual account with an entry', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US')
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(dialog.getByText('Fill in this field.')).toBeVisible()
    await dialog.getByLabel('Name').fill('Cash box')
    await dialog.getByLabel('Balance today').fill('50.25')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Cash box' })).toBeVisible()
    expect(await sent(request)).toMatchObject({ kind: 'cash', currency: 'EUR', balance: '50.25' })

    await page.getByRole('button', { name: 'Set balance' }).click()
    await dialog.getByLabel('Balance today').fill('1,200')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).amount).toBe('1200')

    await page.getByRole('button', { name: 'Add transaction' }).click()
    await dialog.getByLabel('Amount').fill('3.50')
    await dialog.getByLabel('Name').fill('Ice cream')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add transaction' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).amount).toBe('-3.50')
    const row = page.getByRole('listitem').filter({ hasText: 'Ice cream' })
    await expect(row).toContainText('Entered by hand')

    await row.getByRole('button', { name: /^Change Ice cream/ }).click()
    await expect(dialog.getByLabel('Amount')).toHaveValue('3.50')
    await dialog.getByRole('combobox', { name: 'Money' }).selectOption('received')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(row).toContainText('+€3.50')
    await expectAccessible(page)
    await row.getByRole('button', { name: /^Delete Ice cream/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
    await expect(row).toHaveCount(0)
  })

  test('imports a CSV file with a mapping and a doubtful row, and undoes it', async ({ page, request }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('link', { name: 'Import file' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Import into Holiday savings' })).toBeVisible()
    await page.getByLabel('File from your bank').setInputFiles({
      name: 'turnover.csv',
      mimeType: 'text/csv',
      buffer: Buffer.from('Day;Payee;Amount\n'),
    })
    await expect(page.getByText('Choose the booking date, the date format')).toBeVisible()
    await page.getByRole('combobox', { name: 'Date format' }).selectOption('DD.MM.YYYY')
    await page.getByRole('button', { name: 'Update preview' }).click()
    await expect(page.getByRole('button', { name: 'Import 2 transactions' })).toBeVisible()
    await expect(page.getByText('Row 5: unreadable field Amount')).toBeVisible()
    await expect(page.getByText('Corner Bakery')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('checkbox', { name: 'Import row 4' }).click()
    await page.getByRole('button', { name: 'Import 3 transactions' }).click()
    await expect(page).toHaveURL(`/en-US/accounts/${savings}`)
    const fields = await sent(request)
    expect(fields.include).toBe('[4]')
    expect(fields.digest).toBe('digest-1')
    expect(JSON.parse(fields.mapping).date_format).toBe('DD.MM.YYYY')

    await expectAccessible(page)
    await page.getByRole('button', { name: /^Undo import of/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Undo import' }).click()
    await expect(page.getByText('No file is imported.')).toBeVisible()
  })

  test('downloads the three exports', async ({ page }) => {
    await page.goto('/en-US/settings')
    for (const [button, name] of [
      ['Download accounts (CSV)', 'accounts.csv'],
      ['Download transactions (CSV)', 'transactions.csv'],
      ['Download all data (JSON)', 'data.json'],
    ] as const) {
      const download = page.waitForEvent('download')
      await page.getByRole('button', { name: button }).click()
      expect((await download).suggestedFilename()).toBe(name)
    }
    await expectAccessible(page)
  })

  test('deletes the own account after a confirmation', async ({ page }) => {
    await page.goto('/de-DE/settings')
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Konto löschen' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Konto löschen' }).click()
    await expect(page).toHaveURL('/de-DE/sign-in')
  })

  test('shows the statistics of a person and of the household', async ({ page }) => {
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Statistics' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Statistics' })).toBeVisible()
    await expect(page.getByText('This month is not over yet.')).toBeVisible()
    const income = page.getByRole('link', { name: /^Income, / }).first()
    const own = await income.textContent()
    await page.getByLabel('Figures of').selectOption('household')
    await expect(page).toHaveURL(/view=household/)
    await expect(income).not.toHaveText(own!)
    await expect(page.getByRole('img', { name: /Bar chart of income and spending/ })).toBeVisible()
    await expect(page.getByRole('img', { name: /Line chart of the balances/ })).toBeVisible()
    // The right end of a chart is the running month. Its tooltip works under the policy of the app.
    const running = new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric' }).format(new Date())
    for (const [name, amounts] of [
      [/Bar chart/, ['Income', '€1,710.00', 'Spending', '€1,140.00']],
      [/Line chart/, ['Balance', '€5,352.00']],
    ] as const) {
      const chart = page.getByRole('img', { name })
      await chart.scrollIntoViewIfNeeded()
      await expect(chart).not.toContainText(running)
      const box = (await chart.boundingBox())!
      // The chart answers a moving pointer, and only once it has wired its events: move until it does.
      let x = box.width - 20
      await expect(async () => {
        x = x === box.width - 20 ? box.width - 24 : box.width - 20
        await chart.hover({ position: { x, y: box.height / 2 } })
        await expect(chart).toContainText(running, { timeout: 500 })
      }).toPass()
      for (const text of amounts) await expect(chart).toContainText(text)
    }
    await expectAccessible(page)
  })

  test('keeps the month and the comparison after a reload', async ({ page }) => {
    await page.goto('/en-US/statistics')
    const next = page.getByRole('button', { name: 'Next month' })
    await expect(next).toBeDisabled()
    await page.getByRole('button', { name: 'Previous month' }).click()
    await expect(page.getByText('This month is not over yet.')).toBeHidden()
    await page.getByLabel('Compare with').selectOption('average')
    await expect(page).toHaveURL(/month=\d{4}-\d{2}.*compare=average/)
    await expect(page.getByText('Average over 12 months')).toBeVisible()
    const address = page.url()
    await page.reload()
    await expect(page.getByLabel('Compare with')).toHaveValue('average')
    await expect(next).toBeEnabled()
    expect(page.url()).toBe(address)
  })

  test('opens the list behind a figure and keeps the choice on the way back', async ({ page }) => {
    await page.goto('/en-US/statistics?view=household&compare=last_year')
    await page
      .getByRole('link', { name: /^Living, / })
      .first()
      .click()
    await expect(page.getByRole('heading', { level: 1, name: /^Spending, / })).toBeVisible()
    await expect(page).toHaveURL(/statistics\/transactions\?.*currency=EUR.*figure=spending.*category_id=/)
    await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(5)
    await expectAccessible(page)
    await page.getByRole('link', { name: 'Back to statistics' }).click()
    await expect(page.getByLabel('Figures of')).toHaveValue('household')
    await expect(page.getByLabel('Compare with')).toHaveValue('last_year')
  })

  test('shows what counts beside what was booked', async ({ page }) => {
    await page.goto('/en-US/statistics/transactions?currency=EUR&figure=spending')
    const rows = page.getByRole('main').getByRole('listitem')
    await expect(rows).toHaveCount(5)
    // The transactions of the joint account count half for a person.
    await expect(rows.getByText(/^Booked: /)).toHaveCount(2)
  })

  test('has the data of a chart in a table below it', async ({ page }) => {
    await page.goto('/en-US/statistics')
    const months = page.getByRole('region', { name: 'Income and spending per month' })
    await months.getByText('Show as table').click()
    await expect(months.getByRole('row')).toHaveCount(14)
    await months
      .getByRole('link', { name: /^Spending, / })
      .first()
      .click()
    await expect(page.getByRole('heading', { level: 1, name: /^Spending, / })).toBeVisible()
  })

  test('leads from empty statistics to the bank access', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/statistics')
    await expect(page.getByText('No figures for this month')).toBeVisible()
    await page.getByRole('main').getByRole('link', { name: 'Connect a bank' }).click()
    await expect(page).toHaveURL('/en-US/bank-access')
  })

  test.describe('when the statistics do not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/statistics')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'Spending by category' })).toBeVisible()
    })
  })

  test('shows the net worth of a person and of the household', async ({ page }) => {
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Net worth' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Net worth' })).toBeVisible()
    const figures = page.getByRole('main').getByRole('definition')
    await expect(figures).toHaveCount(3)
    const own = await figures.first().textContent()
    const rows = page.getByRole('region', { name: 'Accounts in this month' }).getByRole('listitem')
    await expect(rows.filter({ hasText: 'Joint account' })).toContainText('€1,728.39')
    await expect(page.getByRole('img', { name: /Line chart of the net worth/ })).toBeVisible()
    const course = page.getByRole('region', { name: 'Course' })
    await course.getByText('Show as table').click()
    await expect(course.getByRole('row')).toHaveCount(14)
    await expectAccessible(page)

    await page.getByLabel('Figures of').selectOption('household')
    await expect(page).toHaveURL(/view=household/)
    await expect(page).not.toHaveURL(/compare=/)
    await expect(figures.first()).not.toHaveText(own!)
    await expect(rows.filter({ hasText: 'Joint account' })).toContainText('€3,456.78')
    await expect(rows.filter({ hasText: 'Everyday account' })).toHaveCount(0)

    await page.getByRole('button', { name: 'Previous month' }).click()
    await expect(page.getByText('This month is not over yet.')).toBeHidden()
    const address = page.url()
    await page.reload()
    expect(page.url()).toBe(address)
    await expect(page.getByLabel('Figures of')).toHaveValue('household')
    await expect(page.getByRole('button', { name: 'Next month' })).toBeEnabled()

    await rows.getByRole('link', { name: 'Joint account' }).click()
    await expect(page).toHaveURL(`/en-US/accounts/${joint}`)
  })

  test('adds a depot without an IBAN and counts it', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US')
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name').fill('Broker')
    await dialog.getByRole('combobox', { name: 'Kind' }).selectOption('depot')
    await expect(dialog.getByLabel('IBAN')).toHaveCount(0)
    await dialog.getByLabel('Balance today').fill('5000')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Broker' })).toBeVisible()
    expect(await sent(request)).toMatchObject({ kind: 'depot', balance: '5000' })
    expect(await sent(request)).not.toHaveProperty('iban')

    await page.getByRole('link', { name: 'Net worth' }).click()
    const row = page.getByRole('region', { name: 'Accounts in this month' }).getByRole('listitem')
    await expect(row).toContainText('Depot')
    await expect(row).toContainText('€5,000.00')
  })

  test('leads from an empty net worth to the accounts', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/net-worth')
    await expect(page.getByText('No net worth for these months')).toBeVisible()
    await page.getByRole('main').getByRole('link', { name: 'Open accounts' }).click()
    await expect(page).toHaveURL('/en-US')
  })

  test.describe('when the net worth does not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/net-worth')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'Accounts in this month' })).toBeVisible()
    })
  })

  test('confirms, rejects and brings back a suggestion', async ({ page, request }) => {
    await page.goto('/en-US/contracts')
    const suggestions = page.getByRole('region', { name: 'Suggestions', exact: true })
    await expect(suggestions.getByRole('listitem').filter({ hasText: 'Bike Insurance' })).toContainText(
      'Rests on 2 payments only',
    )
    await expectAccessible(page)

    await page.getByRole('button', { name: 'Confirm Streaming Box' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel('Amount of one payment')).toHaveValue('9.99')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add contract' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ amount: '9.99', counterparty_name: 'Streaming Box' })
    await expect(page.getByRole('region', { name: 'Running contracts' })).toContainText('Streaming Box')

    await page.getByRole('button', { name: 'Reject Bike Insurance' }).click()
    const ask = page.getByRole('alertdialog')
    await expect(ask).toContainText('does not suggest it again')
    await ask.getByRole('button', { name: 'Reject' }).click()
    await expect(suggestions).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('region', { name: 'Rejected suggestions' })).toContainText('Bike Insurance')
    await page.getByRole('button', { name: 'Bring back Bike Insurance' }).click()
    await expect(suggestions).toContainText('Bike Insurance')
  })

  test('adds, changes and deletes a contract by hand', async ({ page, request }) => {
    await page.goto('/de-DE/contracts')
    await page.getByRole('button', { name: 'Vertrag anlegen' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Vertrag anlegen' }).click()
    await expect(dialog.getByText('Wähle ein Konto.')).toBeVisible()
    await expectAccessible(page)
    await dialog.getByLabel('Name', { exact: true }).fill('Zeitung')
    await dialog.getByLabel('Bezahlt von').selectOption({ label: 'Everyday account' })
    await dialog.getByLabel('Betrag einer Zahlung').fill('24,50')
    await dialog.getByLabel('Nächste Fälligkeit').fill('2027-01-15')
    await dialog.getByLabel('Verlängert sich nach dem Enddatum von selbst').check()
    await dialog.getByLabel('Enddatum', { exact: true }).fill('2027-12-31')
    await dialog.getByRole('button', { name: 'Vertrag anlegen' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ amount: '24.50', currency: 'EUR', renewal_months: 12 })

    await page.getByRole('button', { name: 'Bearbeiten Zeitung' }).click()
    await dialog.getByLabel('Name', { exact: true }).fill('Wochenzeitung')
    await dialog.getByRole('button', { name: 'Speichern' }).click()
    await expect(dialog).toBeHidden()
    await page.getByRole('button', { name: 'Löschen Wochenzeitung' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Löschen' }).click()
    await expect(page.getByRole('heading', { name: 'Wochenzeitung' })).toHaveCount(0)
  })

  test('sums the own part and the household apart', async ({ page }) => {
    await page.goto('/en-US/contracts')
    const costs = page.getByRole('region', { name: 'Costs' })
    await expect(costs).toContainText('€395.88')
    await expect(page.getByRole('region', { name: 'Running contracts' })).toContainText('Your part: €20.00')
    await expect(page.getByRole('region', { name: 'Ended contracts' })).toContainText('Old gym')
    await page.getByLabel('View').selectOption('household')
    await expect(page).toHaveURL('/en-US/contracts?view=household')
    await expect(costs).toContainText('€480.00')
    await page.reload()
    await expect(page.getByRole('region', { name: 'Running contracts' })).toContainText('Home internet')
    await expect(page.getByText('Phone plan')).toHaveCount(0)
  })

  test('offers to add a contract when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/contracts')
    await expect(page.getByText('No contracts yet')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Add contract' }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
  })

  test('shows the budgets and opens the list behind what is spent', async ({ page }) => {
    await page.goto('/en-US/budgets')
    const month = page.getByRole('region', { name: 'This month' })
    await expect(month.getByRole('listitem')).toHaveCount(2)
    const groceries = month.getByRole('listitem').filter({ hasText: 'Groceries' })
    await expect(groceries).toContainText('On track')
    await expect(groceries).toContainText('€200.00 left')
    await expect(groceries).toContainText('Includes €20.00 carried over')
    await expect(groceries).toContainText('Expected by the end of the month: €250.00')
    await expect(month).toContainText('Tight')
    const year = page.getByRole('region', { name: 'This year' })
    await expect(year).toContainText('Over budget')
    await expect(year).toContainText('€12.50 over')
    await expect(year).toContainText('No expected end yet')
    await expectAccessible(page)

    await groceries.getByRole('link', { name: /€120.00 spent/ }).click()
    await expect(page).toHaveURL(/\/statistics\/transactions\?.*view=person/)
    await expect(page).toHaveURL(/category_id=.+&category_id=/)
    await expect(page).toHaveURL(/figure=spending/)
  })

  test('switches to the budgets of the household', async ({ page }) => {
    await page.goto('/en-US/budgets')
    await page.getByLabel('Budgets of').selectOption({ label: 'Home' })
    await expect(page.getByRole('listitem').filter({ hasText: '€490.00 left' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'This year' })).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('link', { name: /€410.00 spent/ })).toHaveAttribute('href', /view=household/)
  })

  test('adds, changes and deletes a budget', async ({ page, request }) => {
    await page.goto('/en-US/budgets')
    await page.getByRole('button', { name: 'Create budget' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Create budget' }).click()
    await expect(dialog.getByText('Choose a category.')).toBeVisible()
    await expect(dialog.getByLabel('Currency')).toHaveValue('EUR')
    await expectAccessible(page)
    await dialog.getByLabel('Category').selectOption({ label: 'Living' })
    await dialog.getByLabel('Limit').fill('750')
    await dialog.getByLabel('Carry over what is left').check()
    await dialog.getByRole('button', { name: 'Create budget' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ amount: '750', period: 'monthly', carry_over: true })
    const item = page
      .getByRole('listitem')
      .filter({ has: page.getByRole('heading', { name: 'Living', exact: true }) })
    await expect(item).toContainText('€750.00 left')

    await page.getByRole('button', { name: 'Change Living', exact: true }).click()
    await expect(dialog.getByLabel('Category')).toHaveCount(0)
    await dialog.getByLabel('Limit').fill('800')
    await dialog.getByLabel('Carry over what is left').uncheck()
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toEqual({ amount: '800', carry_over: false })

    await page.getByRole('button', { name: 'Delete Living', exact: true }).click()
    const ask = page.getByRole('alertdialog')
    await expect(ask).toContainText('Your transactions stay.')
    await ask.getByRole('button', { name: 'Delete budget' }).click()
    await expect(item).toHaveCount(0)
  })

  test('offers to create a budget when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/budgets')
    await expect(page.getByText('No budget yet')).toBeVisible()
    await expectAccessible(page)
  })

  test.describe('when the budgets do not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/budgets')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'This month' })).toBeVisible()
    })
  })

  test('shows the goals with the verdict of the forecast', async ({ page }) => {
    await page.goto('/en-US/goals')
    await expect(
      page.getByText(
        'Your goals need €150.00 a month. The forecast expects €520.00 to be left. That is enough.',
      ),
    ).toBeVisible()
    const list = page.getByRole('main').getByRole('listitem')
    await expect(list.filter({ hasText: 'Summer holiday' })).toContainText('Save €150.00 a month')
    await expect(list.filter({ hasText: 'Emergency fund' })).toContainText('Reached')
    await expect(list.filter({ hasText: 'New bike' })).toContainText('The account is no longer available.')
    await expectAccessible(page)
    await page.getByLabel('Goals of').selectOption({ label: 'Home' })
    await expect(page.getByText('That is not enough.')).toBeVisible()
    await page.getByRole('link', { name: /Show forecast/ }).click()
    await expect(page).toHaveURL(/\/forecast\?view=household&currency=EUR$/)
  })

  test.describe('with a taken account', () => {
    test.use({ allowStatuses: [401, 409] })
    test('adds and deletes a goal', async ({ page }) => {
      await page.goto('/en-US/goals')
      await page.getByRole('button', { name: 'Create goal' }).click()
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('button', { name: 'Create goal' }).click()
      await expect(dialog.getByText('Enter a name.')).toBeVisible()
      await expect(dialog.getByText('Choose an account.')).toBeVisible()
      await dialog.getByLabel('Name').fill('Camera')
      await dialog.getByLabel('Amount to reach').fill('800')
      await dialog.getByLabel('Account', { exact: true }).selectOption({ label: 'Holiday savings' })
      await dialog.getByRole('button', { name: 'Create goal' }).click()
      await expect(dialog.getByText('This account already serves another goal.')).toBeVisible()
      await dialog.getByLabel('What is saved').selectOption({ label: 'Amount I enter' })
      await dialog.getByLabel('Saved so far').fill('200')
      await expectAccessible(page)
      await dialog.getByRole('button', { name: 'Create goal' }).click()
      await expect(dialog).toBeHidden()
      const camera = page.getByRole('main').getByRole('listitem').filter({ hasText: 'Camera' })
      await expect(camera).toContainText('€200.00 saved of €800.00')
      await camera.getByRole('button', { name: 'Delete' }).click()
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete goal' }).click()
      await expect(camera).toHaveCount(0)
    })
  })

  test('offers to create a goal when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/goals')
    await expect(page.getByText('No savings goal yet')).toBeVisible()
    await expectAccessible(page)
  })

  test('shows the forecast with its range and what it is based on', async ({ page }) => {
    await page.goto('/en-US/forecast')
    const main = page.getByRole('main')
    await expect(main.getByText('Balance today')).toBeVisible()
    await expect(main.getByText('Left per month')).toBeVisible()
    await expect(main.getByRole('img', { name: 'Line of the expected balance with its range' })).toBeVisible()
    await expect(main.getByText('Averages of 12 full months, and your contracts ahead.')).toBeVisible()
    await main.getByText('Show as table').click()
    await expect(main.getByRole('row')).toHaveCount(14)
    await expectAccessible(page)
    await page.getByLabel('Figures of').selectOption('household')
    await expect(page).toHaveURL(/view=household/)
  })

  test('says why there is no forecast yet', async ({ page, request }) => {
    await mock(request, 'short-history')
    await page.goto('/en-US/forecast')
    await expect(page.getByText('No forecast yet.')).toBeVisible()
    await expect(page.getByText('Balance today')).toBeVisible()
    await page.goto('/en-US/goals')
    await expect(page.getByText('the forecast needs at least 3 full months')).toBeVisible()
  })

  test('leads from an empty forecast to the accounts', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/forecast')
    await expect(page.getByText('No account to forecast')).toBeVisible()
    await page.getByRole('link', { name: 'Go to accounts' }).click()
    await expect(page).toHaveURL('/en-US')
  })

  test.describe('when the forecast does not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/forecast')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'Per month' })).toBeVisible()
    })

    test('still shows the goals', async ({ page }) => {
      await page.route('**/v1/forecast*', (route) => route.fulfill({ status: 500 }))
      await page.goto('/en-US/goals')
      await expect(page.getByRole('heading', { level: 2, name: 'Summer holiday' })).toBeVisible()
    })
  })

  test('creates a project, adds a transaction, takes it out and closes it', async ({ page }) => {
    await page.goto('/en-US/projects')
    await expect(page.getByRole('link', { name: 'Summer trip' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Create project' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name').fill('Holiday')
    await dialog.getByLabel('Budget').fill('500')
    await dialog.getByRole('button', { name: 'Create project' }).click()
    await page.getByRole('link', { name: 'Holiday' }).click()
    await expect(page.getByText('No transaction is in this project.')).toBeVisible()

    await page.getByRole('link', { name: 'Choose transactions' }).click()
    await page
      .getByRole('button', { name: /^Add to project Corner Bakery/ })
      .first()
      .click()
    await dialog.getByLabel('Your project').selectOption({ label: 'Holiday' })
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('button', { name: /^Project: Holiday/ })).toBeVisible()
    await expectAccessible(page)

    await page.getByRole('link', { name: 'Projects', exact: true }).click()
    await page.getByRole('link', { name: 'Holiday' }).click()
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(1)
    await expect(page.getByRole('heading', { name: 'By category, EUR' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: /^Take out/ }).press('Enter')
    await expect(page.getByText('Nothing spent yet.')).toBeVisible()
    await expect(page.getByRole('heading', { level: 2, name: 'Transactions', exact: true })).toBeFocused()

    await page.getByRole('button', { name: 'Close', exact: true }).press('Enter')
    await expect(page.getByRole('button', { name: 'Reopen' })).toBeFocused()
    await expect(page.getByRole('link', { name: 'Choose transactions' })).toHaveCount(0)
    await page.getByRole('button', { name: 'Reopen' }).press('Enter')
    await expect(page.getByRole('button', { name: 'Close', exact: true })).toBeFocused()
  })

  test('moves the focus to the next row after taking one out', async ({ page }) => {
    await page.goto('/en-US/transactions')
    for (const nth of [0, 1]) {
      await page
        .getByRole('button', { name: /^Add to project/ })
        .nth(nth)
        .click()
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Your project').selectOption({ label: 'Summer trip' })
      await dialog.getByRole('button', { name: 'Save' }).click()
      await expect(dialog).toHaveCount(0)
    }
    await page.goto('/en-US/projects/01970000-0000-7000-8000-000000000800')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(3)
    await rows
      .first()
      .getByRole('button', { name: /^Take out/ })
      .press('Enter')
    await expect(rows).toHaveCount(2)
    await expect(rows.first()).toBeFocused()
    // The last row has no next one, so the one before it takes the focus.
    await rows
      .last()
      .getByRole('button', { name: /^Take out/ })
      .press('Enter')
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toBeFocused()
  })

  test('adds and takes out several shown transactions at once', async ({ page }) => {
    await page.goto('/en-US/transactions')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(50)
    await page.getByRole('checkbox', { name: 'Select all shown (50)' }).check()
    await page.getByRole('button', { name: 'Add to project', exact: true }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Kitchen' })).toContainText(
      'not from a household account',
    )
    await expect(page.getByRole('checkbox', { name: 'Select all shown (50)' })).toBeFocused()

    await page.getByRole('checkbox', { name: 'Select all shown (50)' }).check()
    await page.getByRole('button', { name: 'Take out of project' }).click()
    await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
    await dialog.getByRole('button', { name: 'Take out', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'taken out of Kitchen' })).toBeVisible()
  })

  test.describe('with a selection above one request', () => {
    test.use({ allowStatuses: [401, 409, 500] })

    const kitchen = '01970000-0000-7000-8000-000000000801'
    const cors = () => ({
      'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
      'Access-Control-Allow-Credentials': 'true',
    })

    // 150 rows, so that a save takes two requests. The first one stores 100, and `second` answers the
    // next one. Rows to take out start with their first 100 in the project.
    async function selectAll(page: Page, action: 'add' | 'remove', second: (route: Route) => Promise<void>) {
      let requests = 0
      await page.route('**/v1/transactions?*', async (route) => {
        const response = await route.fetch()
        const body = await response.json()
        const items = Array.from({ length: 150 }, (_, n) => ({
          ...body.items[0],
          id: `01970000-0000-7000-9000-${String(n).padStart(12, '0')}`,
          project_ids: action === 'remove' && requests === 0 && n < 100 ? [kitchen] : [],
        }))
        await route.fulfill({ response, json: { items, next_cursor: null } })
      })
      await page.route(`**/v1/projects/*/${action}-transactions`, async (route) => {
        requests++
        if (requests === 2) return second(route)
        const changed = (route.request().postDataJSON().transaction_ids as string[]).length
        await route.fulfill({ headers: cors(), json: { changed, moved: 0, skipped: [] } })
      })
      await page.goto('/en-US/transactions')
      await page.getByRole('checkbox', { name: 'Select all shown (150)' }).check()
      const title = action === 'add' ? 'Add to project' : 'Take out of project'
      await page.getByRole('button', { name: title, exact: true }).click()
    }

    const fail = (status: number, code: string) => (route: Route) =>
      route.fulfill({ status, headers: cors(), json: { title: 'x', status, code } })

    test('reports what is stored when the project was closed meanwhile', async ({ page }) => {
      await selectAll(page, 'add', async (route) => {
        await page.request.post(`${apiOrigin}/v1/projects/${kitchen}/close`)
        await fail(409, 'project_closed')(route)
      })
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
      const reread = page.waitForResponse((response) => response.url().endsWith('/v1/projects?limit=200'))
      await dialog.getByRole('button', { name: 'Add', exact: true }).click()
      await reread
      await expect(dialog.getByRole('alert')).toBeVisible()
      await expect(dialog.getByLabel('Project')).toHaveValue(kitchen)
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(page.getByText('100 transactions added to Kitchen.')).toBeVisible()
    })

    test('reports what is stored when another project is chosen', async ({ page }) => {
      await selectAll(page, 'add', fail(500, 'internal'))
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
      await dialog.getByRole('button', { name: 'Add', exact: true }).click()
      await expect(dialog.getByRole('alert')).toBeVisible()
      await dialog.getByLabel('Project').selectOption({ label: 'Summer trip' })
      await dialog.getByRole('button', { name: 'Add', exact: true }).click()
      await expect(page.getByText('100 transactions added to Kitchen.')).toBeVisible()
      await expect(page.getByText('150 transactions added to Summer trip.')).toBeVisible()
    })

    test('takes out the rest when no row of it is in the project', async ({ page }) => {
      await selectAll(page, 'remove', fail(500, 'internal'))
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
      await dialog.getByRole('button', { name: 'Take out', exact: true }).click()
      await expect(dialog.getByRole('alert')).toBeVisible()
      await expect(dialog.getByLabel('Project')).toHaveValue(kitchen)
      await dialog.getByRole('button', { name: 'Take out', exact: true }).click()
      await expect(page.getByText('150 transactions taken out of Kitchen.')).toBeVisible()
    })
  })

  test('offers to create a project when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/projects')
    await expect(page.getByText('No project yet')).toBeVisible()
  })

  test.describe('without an answer of the API', () => {
    test.use({ allowStatuses: [401, 500] })

    test('offers to load the projects again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.route('**/v1/projects*', (route) =>
        route.fulfill({
          status: 500,
          headers: {
            'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
            'Access-Control-Allow-Credentials': 'true',
          },
          json: { title: 'x', status: 500, code: 'internal' },
        }),
      )
      await page.goto('/en-US/projects')
      await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    })
  })

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 360, height: 800 } })

    test('shows an answer without scrolling sideways', async ({ page, request }) => {
      await mock(request, 'ask-on')
      await page.goto('/de-DE/questions')
      await page.getByLabel('Deine Frage').fill('Was haben Lebensmittel gekostet?')
      await page.getByRole('button', { name: 'Fragen', exact: true }).click()
      await expect(page.getByRole('heading', { level: 3 })).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
    for (const locale of ['en-US', 'de-DE']) {
      test(`no page scrolls sideways in ${locale}`, async ({ page }) => {
        for (const path of [
          '',
          `/accounts/${joint}`,
          `/accounts/${savings}`,
          `/import/${savings}`,
          '/transactions',
          '/statistics',
          '/statistics?view=household&compare=average',
          '/statistics/transactions?currency=EUR&figure=spending',
          '/net-worth',
          '/forecast',
          '/contracts',
          '/budgets',
          '/goals',
          '/projects',
          '/projects/01970000-0000-7000-8000-000000000800',
          '/categories',
          '/rules',
          '/questions',
          '/household',
          '/bank-access',
          '/settings',
        ]) {
          await page.goto(`/${locale}${path}`)
          await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
          await page.waitForLoadState('load')
          await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
          await expectNoSidewaysScroll(page)
        }
        for (const path of [
          '/net-worth',
          '/forecast',
          '/contracts',
          '/budgets',
          '/goals',
          '/projects',
          '/projects/01970000-0000-7000-8000-000000000800',
          '/categories',
          '/rules',
          '/bank-access',
        ]) {
          await page.goto(`/${locale}${path}`)
          await expect(
            page.getByRole('heading', { level: path === '/bank-access' ? 3 : 2 }).first(),
          ).toBeVisible()
          await expectAccessible(page)
        }
      })
    }

    test('opens the menu and closes it after a choice', async ({ page }) => {
      await page.goto('/en-US')
      await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
      const menu = page.getByRole('dialog')
      await expect(menu.getByRole('link', { name: /Imprint/ })).toBeVisible()
      await menu.getByRole('link', { name: 'Household' }).click()
      await expect(menu).toBeHidden()
      await expect(page).toHaveURL('/en-US/household')
    })
  })
})

test.describe('installable app', () => {
  test('offers a manifest with icons that load', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US')
    const href = await page.locator('link[rel="manifest"]').getAttribute('href')
    const touch = await page.locator('link[rel="apple-touch-icon"]').getAttribute('href')
    const manifest = await (await page.request.get(href!)).json()
    expect(manifest).toMatchObject({ name: 'Cashflut', display: 'standalone', start_url: './' })
    const base = new URL(href!, page.url())
    for (const src of [...manifest.icons.map((icon: { src: string }) => icon.src), touch!]) {
      const response = await page.request.get(new URL(src, base).href)
      expect(response.headers()['content-type'], src).toBe('image/png')
    }
    expect(await page.evaluate(() => navigator.serviceWorker.getRegistrations())).toEqual([])
  })
})

test.describe('a new version', () => {
  // The reload of the second test meets one page file that is gone.
  test.use({ allowStatuses: [401, 404] })

  test('leaves the field that somebody types in alone and says so', async ({ page, context }) => {
    await signIn(context)
    await page.clock.install()
    await page.goto('/en-US/transactions')
    const search = page.getByRole('searchbox')
    await expect(search).toBeVisible()
    await page.route('**/_nuxt/builds/latest.json*', (route) =>
      route.fulfill({ json: { id: 'new', timestamp: 1 } }),
    )
    // Two steps: Nuxt starts its hourly timer only when the page is idle.
    await page.clock.fastForward(5000)
    await page.clock.fastForward('01:01:00')
    await expect(page.getByText('A new version is ready.')).toBeVisible()
    await search.pressSequentially('bread')
    // The search puts the term into the address. That must not reload the page.
    await page.clock.fastForward(2000)
    await expect(page).toHaveURL(/bread/)
    await expect(search).toBeFocused()
    await expect(search).toHaveValue('bread')
    await expect(page.getByRole('button', { name: 'Reload' })).toBeVisible()
  })

  test('loads the target anew when its page file is gone', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await page.waitForLoadState('networkidle')
    await page.evaluate(() => Object.assign(window, { before: true }))
    // Nuxt has fetched the pages of the visible links already. The settings are behind a menu.
    // The first file it asks for stays gone until the app loads a document again.
    let gone: string | undefined
    let reloaded = false
    page.on('request', (request) => {
      if (request.resourceType() === 'document') reloaded = true
    })
    await page.route('**/_nuxt/*.js', (route) => {
      gone ??= route.request().url()
      return !reloaded && route.request().url() === gone ? route.fulfill({ status: 404 }) : route.continue()
    })
    await page.getByRole('button', { name: /Open your menu/ }).click()
    await page.getByRole('menuitem', { name: 'Settings' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
    await expect(page).toHaveURL(/\/en-US\/settings$/)
    expect(await page.evaluate(() => 'before' in window)).toBe(false)
  })
})

test.describe('notifications', () => {
  // The browser of the test has no push service, so the push manager is a stand-in that keeps the
  // subscription across a reload.
  test.beforeEach(async ({ context }) => {
    await signIn(context)
    await context.grantPermissions(['notifications'])
    await context.addInitScript(() => {
      const current = () => {
        const stored = localStorage.getItem('e2e-push')
        if (!stored) return null
        return {
          options: { applicationServerKey: new Uint8Array(JSON.parse(stored) as number[]).buffer },
          toJSON: () => ({ endpoint: 'https://push.example.com/a', keys: { p256dh: 'p', auth: 'a' } }),
          unsubscribe: async () => localStorage.removeItem('e2e-push') === undefined,
        }
      }
      PushManager.prototype.getSubscription = async () => current() as unknown as PushSubscription
      PushManager.prototype.subscribe = async (options) => {
        const key = options!.applicationServerKey as Uint8Array
        localStorage.setItem('e2e-push', JSON.stringify([...key]))
        return current() as unknown as PushSubscription
      }
      Object.defineProperty(Notification, 'permission', { get: () => 'granted' })
      Notification.requestPermission = async () => 'granted'
    })
  })

  const device = (page: Page) => page.evaluate(() => localStorage.getItem('cashflut-push-subscription'))

  test('switches on and off for this device', async ({ page }) => {
    await page.goto('/en-US/settings')
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await expect(toggle).not.toBeChecked()
    await toggle.click()
    await expect(toggle).toBeChecked()
    expect(await device(page)).toContain('en-US')
    await page.reload()
    await expect(toggle).toBeChecked()
    await expectAccessible(page)
    await toggle.click()
    await expect(toggle).not.toBeChecked()
    expect(await device(page)).toBeNull()
  })

  test('ends on the device with the sign-out', async ({ page }) => {
    await page.goto('/en-US/settings')
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await toggle.click()
    await expect(toggle).toBeChecked()
    const deleted = page.waitForRequest(
      (request) => request.method() === 'DELETE' && request.url().includes('/v1/push/subscriptions/'),
    )
    await page.getByRole('button', { name: /Open your menu/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await deleted
    await expect(page).toHaveURL(/sign-in/)
    expect(await device(page)).toBeNull()
  })
})
