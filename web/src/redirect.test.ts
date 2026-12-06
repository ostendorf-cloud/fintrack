import { describe, expect, it } from 'vitest'

import { safeRedirect } from './redirect'

describe('safeRedirect', () => {
  it('keeps an in-app path with query and hash', () => {
    expect(safeRedirect('/de/accounts?tab=cards#top')).toBe('/de/accounts?tab=cards#top')
  })

  it.each([
    ['an absolute URL', 'https://evil.example/login'],
    ['a protocol relative URL', '//evil.example/login'],
    ['a backslash path', '/\\evil.example'],
    ['a relative path', 'accounts'],
    ['an empty string', ''],
    ['an array', ['/de']],
    ['nothing', undefined],
  ])('drops %s', (_name, value) => {
    expect(safeRedirect(value)).toBeUndefined()
  })
})
