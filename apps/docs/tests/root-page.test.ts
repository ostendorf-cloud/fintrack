// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { rootPage } from '../build/root-page.ts'

test('rootPage links both languages, names the alternates and has no inline script', () => {
  const page = rootPage('https://docs.example.com/base', '/base', 'en-US', 'example')
  assert.match(page, /<h1>example docs<\/h1>/)
  assert.match(page, /href="\/base\/de-DE\/" lang="de-DE"/)
  assert.match(page, /href="\/base\/en-US\/" lang="en-US"/)
  assert.match(page, /hreflang="en-US" href="https:\/\/docs\.example\.com\/base\/en-US\/"/)
  assert.match(page, /hreflang="x-default" href="https:\/\/docs\.example\.com\/base\/en-US\/"/)
  assert.match(page, /<script src="\/base\/choose-language\.js"><\/script>/)
  assert.doesNotMatch(page, /<script>/i)
})
