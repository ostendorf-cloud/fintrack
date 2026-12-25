// SPDX-License-Identifier: Elastic-2.0

/** The multipart body of an upload. A field that is not text is sent as JSON. */
export function uploadForm(file: File, fields: Record<string, unknown>): FormData {
  const form = new FormData()
  form.append('file', file)
  for (const [name, value] of Object.entries(fields)) {
    if (value === undefined) continue
    form.append(name, typeof value === 'string' ? value : JSON.stringify(value))
  }
  return form
}
