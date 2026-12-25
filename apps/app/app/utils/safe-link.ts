// SPDX-License-Identifier: Elastic-2.0

/** A link from another system, only when it is a web address. Anything else is shown as text. */
export function safeLink(value: string | null | undefined): string | null {
  if (!value) return null
  try {
    const url = new URL(value)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null
  } catch {
    return null
  }
}
