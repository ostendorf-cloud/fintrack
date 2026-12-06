// The typed client reaches the views through provide and inject, so a test hands in the
// mock and the app hands in the real one.
import { inject, type InjectionKey } from 'vue'

import type { FintrackApi } from './client'

export const apiKey: InjectionKey<FintrackApi> = Symbol('api')

/** useApi returns the client the app provided. A view without one is a wiring bug. */
export function useApi(): FintrackApi {
  const api = inject(apiKey)
  if (api === undefined) {
    throw new Error('no FintrackApi provided')
  }
  return api
}
