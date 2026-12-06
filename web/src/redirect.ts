/** safeRedirect returns the in-app path a login may send the operator to. Anything that
 *  could leave the app, such as an absolute URL or a protocol relative one, is dropped. */
export function safeRedirect(value: unknown): string | undefined {
  if (typeof value !== 'string' || !value.startsWith('/')) {
    return undefined
  }
  if (value.startsWith('//') || value.includes('\\')) {
    return undefined
  }
  return value
}
