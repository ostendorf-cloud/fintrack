// The shell's view of the signed in operator. The state is shared, so the router guard,
// which loads it, and the layout, which shows it, read the same ref.
import { isApiError } from '@ostendorf-cloud/govue'
import { ref, type InjectionKey, type Ref } from 'vue'

import type { FintrackApi } from './api/client'
import type { Me } from './api/types'

export interface Session {
  me: Ref<Me | null>
  /** ensure reports whether an operator is signed in, asking the server once. A 401
   *  means no. Any other failure is thrown. */
  ensure(): Promise<boolean>
  signIn(email: string, password: string): Promise<void>
  signOut(): Promise<void>
  /** clear forgets the operator without a request, for a session the server ended. */
  clear(): void
}

export const sessionKey: InjectionKey<Session> = Symbol('session')

export function createSession(api: FintrackApi): Session {
  const me = ref<Me | null>(null)
  // A load started before a clear must not write its answer back.
  let generation = 0

  return {
    me,
    async ensure() {
      if (me.value !== null) {
        return true
      }
      const current = ++generation
      try {
        const answer = await api.me()
        if (current === generation) {
          me.value = answer
        }
        return current === generation
      } catch (error) {
        if (isApiError(error) && error.isUnauthenticated) {
          return false
        }
        throw error
      }
    },
    async signIn(email, password) {
      await api.login(email, password)
      generation++
      me.value = await api.me()
    },
    async signOut() {
      await api.logout()
      generation++
      me.value = null
    },
    clear() {
      generation++
      me.value = null
    },
  }
}
