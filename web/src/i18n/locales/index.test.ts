import { describe, expect, it } from 'vitest'

import { collect, de, en } from '.'

/** keyPaths lists every leaf key of a message tree as a dotted path. */
function keyPaths(tree: object, prefix = ''): string[] {
  return Object.entries(tree).flatMap(([key, value]) =>
    typeof value === 'object' && value !== null
      ? keyPaths(value as object, `${prefix}${key}.`)
      : [`${prefix}${key}`],
  )
}

/** leaves lists every leaf value of a message tree. */
function leaves(tree: object): string[] {
  return Object.values(tree).flatMap((value) =>
    typeof value === 'object' && value !== null ? leaves(value as object) : [String(value)],
  )
}

describe('locales', () => {
  it('has a German and an English file for every feature', () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(de).sort())
  })

  it('translates every German key into English and the reverse', () => {
    expect(keyPaths(en).sort()).toEqual(keyPaths(de).sort())
  })

  it('keeps the placeholders of a message the same in both languages', () => {
    const names = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
    const deLeaves = leaves(de)
    const enLeaves = leaves(en)
    expect(deLeaves.length).toBe(enLeaves.length)
    deLeaves.forEach((text, index) => {
      expect(names(enLeaves[index] ?? ''), text).toEqual(names(text))
    })
  })

  it('leaves no message empty', () => {
    for (const text of [...leaves(de), ...leaves(en)]) {
      expect(text.trim()).not.toBe('')
    }
  })
})

describe('collect', () => {
  it('names a feature after its file', () => {
    expect(collect({ './de/login.json': { title: 'Anmelden' } })).toEqual({
      login: { title: 'Anmelden' },
    })
  })
})
