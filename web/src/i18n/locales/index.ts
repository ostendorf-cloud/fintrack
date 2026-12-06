// One file per feature and locale, merged under the feature's own namespace:
// locales/de/login.json becomes messages.de.login. A feature adds its two files and does
// not edit this index.
type Messages = Record<string, Record<string, unknown>>

/** collect turns the glob result of one locale directory into { feature: tree }. */
export function collect(files: Record<string, unknown>): Messages {
  const messages: Messages = {}
  for (const [path, tree] of Object.entries(files)) {
    const feature = path.replace(/^.*\//, '').replace(/\.json$/, '')
    messages[feature] = tree as Record<string, unknown>
  }
  return messages
}

export const de = collect(import.meta.glob('./de/*.json', { eager: true, import: 'default' }))
export const en = collect(import.meta.glob('./en/*.json', { eager: true, import: 'default' }))
