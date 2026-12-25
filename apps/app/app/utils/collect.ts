// SPDX-License-Identifier: Elastic-2.0

export interface Page<T> {
  items: T[]
  next_cursor?: string | null
}

export interface Collected<T> {
  items: T[]
  /** True when the list has more than the pages that were read. */
  more: boolean
}

/** Follows `next_cursor` until the list ends or `maxPages` pages are read. */
export async function collect<T>(
  read: (cursor: string | undefined) => Promise<Page<T>>,
  maxPages = 25,
): Promise<Collected<T>> {
  const items: T[] = []
  let cursor: string | undefined
  for (let page = 0; page < maxPages; page++) {
    const result = await read(cursor)
    items.push(...result.items)
    cursor = result.next_cursor ?? undefined
    if (!cursor) return { items, more: false }
  }
  return { items, more: true }
}
