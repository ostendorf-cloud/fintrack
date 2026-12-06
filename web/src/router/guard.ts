import type { NavigationGuard } from 'vue-router'

import type { Session } from '../session'
import { preferredLocale } from './locale'

/** createAuthGuard sends a visitor without a session to the login and keeps where they
 *  wanted to go in `redirect`. A signed in operator who opens the login lands on the
 *  dashboard. Every route needs a session unless its meta says `public`. */
export function createAuthGuard(session: Session): NavigationGuard {
  return async (to) => {
    const locale = typeof to.params.locale === 'string' ? to.params.locale : preferredLocale()

    let signedIn: boolean
    try {
      signedIn = await session.ensure()
    } catch {
      // The session store or the network is down. The login view says what to do.
      signedIn = false
    }

    if (to.name === 'login') {
      return signedIn ? { name: 'dashboard', params: { locale } } : true
    }
    if (to.meta.public === true || signedIn) {
      return true
    }
    return { name: 'login', params: { locale }, query: { redirect: to.fullPath } }
  }
}
